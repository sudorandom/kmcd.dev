---
categories: ["article", "engineering"]
tags: ["wireshark", "tshark", "lua", "omnibuf", "networking", "debugging"]
keywords: ["wireshark lua dissector", "custom binary protocol wireshark", "lua 5.4", "tshark ci testing", "omnibuf wireshark"]
date: "2027-01-26T10:00:00Z"
description: "Comparing C plugins, upstream dissectors, HTTP proxies, and Lua 5.4 for inspecting a custom binary wire format, and why portability made Lua the right call for OmniBuf."
cover: "cover.svg"
images: ["/posts/omnibuf-wireshark/cover.svg"]
linktitle: ""
title: "Inspecting OmniBuf with Wireshark"
slug: "omnibuf-wireshark"
type: "posts"
devtoSkip: true
canonical_url: https://kmcd.dev/posts/omnibuf-wireshark/
draft: true
---

Once a binary format goes over the network, I'm going to end up looking at it in Wireshark eventually. The OmniBuf CLI already decodes .obuf files on disk, which helps for saved payloads, yet live HTTP/2, Connect, gRPC, and raw TCP captures are a different story.

Before writing a dissector, I looked at the four ways to actually ship one.

## The Four Options

### 1. A compiled C/C++ Wireshark plugin
Native plugins (.so, .dylib, .dll) are fast and can hook into anything in Wireshark.

The problem is shipping them. Wireshark's plugin ABI breaks between minor releases (4.2, 4.4, 4.6), so I'd have to cross-compile and maintain a matrix of OS, arch, and Wireshark-version builds. Even then, I wouldn't want to download an unsigned .dylib off GitHub and drop it into Wireshark myself.

### 2. Upstreaming a C dissector into Wireshark
Sure, getting a dissector merged into Wireshark itself would mean nobody has to install anything. That's obviously not realistic right now. OmniBuf is brand new, I'm still iterating on the tooling every week, and I'm not going to ask the Wireshark maintainers to carry a C dissector for a format nobody else uses yet.

### 3. Only using proxies and browser extensions
For local HTTPS work, Wireshark is usually more hassle than it's worth because of `SSLKEYLOGFILE`. That's why I also built [omnibuf-devtools](https://github.com/omnibuf/omnibuf-devtools) for Chrome and [omnibuf-mitmproxy](https://github.com/omnibuf/omnibuf-mitmproxy) for mitmproxy and mitmweb.

Those cover browser and local RPC traffic fine, though they don't help when I'm looking at raw TCP/UDP sockets, HTTP/3, or a pcapng file pulled off another machine.

### 4. Pure Lua 5.4
Wireshark, tshark, and termshark all embed Lua. A Lua dissector is just two plain-text files that run on macOS, Linux, and Windows with no build step and no ABI headaches. I can run a one-off capture with `tshark -X lua_script:omnibuf.lua`, and anyone curious can read the entire thing in a few minutes.

Portability made this an easy call.

{{< github-repo repo="omnibuf/omnibuf-wireshark" description="Wireshark, tshark, and termshark Lua 5.4 dissector for OmniBuf, Connect, and gRPC traffic." >}}

## Decoupling the Wire Core from Wireshark

The worst part of writing Wireshark plugins is restarting Wireshark on every edit. I split the project into two files:

* **omnibuf_wire.lua**: A pure Lua 5.4 wire decoder using only `string.unpack`, native bitwise operators, and `utf8.len`. No Wireshark APIs at all.
* **omnibuf.lua**: The thin Wireshark glue that registers protocol fields, maps byte ranges to the hex pane, and handles framing.

That split lets the wire decoder run directly under a standard Lua binary and execute the entire cross-language blind conformance suite (167/167 cases) in milliseconds.

```lua
function M.decode_varint(buf, pos, end_pos)
  local b0 = string.byte(buf, pos)
  if (b0 & 1) ~= 0 then
    return b0 >> 1, pos + 1
  elseif (b0 & 2) ~= 0 then
    return string.unpack("<I2", buf, pos) >> 2, pos + 2
  elseif (b0 & 4) ~= 0 then
    return string.unpack("<I4", buf, pos) >> 3, pos + 4
  elseif b0 == 0 then
    return string.unpack("<I8", buf, pos + 1), pos + 9
  end
  return nil, "reserved varint marker"
end
```

One Lua 5.4 gotcha worth noting: integers are signed 64-bit two's complement. Length bounds checks must use `math.ult(a, b)` so a malformed 0xFFFFFFFFFFFFFFFF length doesn't look like -1, and unsigned 64-bit values need `string.format("%u", val)`.

## Exact Hex-Pane Highlighting

Every decoded field, nested sub-message, array element, and map entry returns its exact 1-based byte range. Wireshark's `tvb(offset, len)` is 0-based, so one tiny helper wires up hex highlighting across the entire tree:

```lua
local function tvb_slice(tvb, base_offset, start_pos, end_pos)
  local offset = base_offset + (start_pos - 1)
  local len = end_pos - start_pos + 1
  return tvb(offset, len < 0 and 0 or len)
end
```

Registering ProtoField entries for field numbers, field names, wire types, and enum labels enables native Wireshark display filters like `omnibuf.field_num == 5` or `omnibuf.string contains "FRA"`.

## Media Types, Streaming Envelopes, and TCP Reassembly

Attaching the dissector to Wireshark's `media_type` table covers HTTP/1.1, HTTP/2, and HTTP/3 automatically, and adding the streaming types to `streaming_content_type` handles HTTP/2 messages split across multiple DATA frames:

```lua
local streaming_types = {
  "application/connect+omnibuf",
  "application/grpc+omnibuf",
  "application/grpc-web+omnibuf",
}

local media_table = DissectorTable.get("media_type")
media_table:add("application/omnibuf", omnibuf_proto)
for _, mt in ipairs(streaming_types) do
  media_table:add(mt, omnibuf_proto)
end

-- Register for HTTP/2 multi-DATA-frame streaming reassembly
local streaming_table = DissectorTable.get("streaming_content_type")
if streaming_table then
  for _, mt in ipairs(streaming_types) do
    streaming_table:add(mt, omnibuf_proto)
  end
end
```

Connect, gRPC, and gRPC-Web streaming responses wrap each message in a 5-byte envelope (1 flags byte plus a 4-byte big-endian length), which the dissector peels frame by frame. Registering for "Decode As" on TCP and UDP covers raw sockets, and Wireshark's desegmentation hooks reassemble frames split across multiple TCP segments.

## Optional Schema Overlay

Schemaless decoding already recovers booleans, signed vs. unsigned ints, floats, strings, arrays, maps, and nested sub-messages, and packets carrying Field #0 display their field names automatically. For compact packets that omit Field #0, the plugin exposes an `omnibuf.schema_path` preference pointing to a `buf build -o schema.json` descriptor to overlay field names and enum labels on top of the wire tree.

## Automated CI Testing with tshark

Because tshark embeds the same Lua engine, the repo checks in tiny pcapng fixtures (unary HTTP/2, Connect streaming, and split-segment raw TCP) and asserts on the decoded output in GitHub Actions:

```sh
tshark -X lua_script:omnibuf.lua \
  -d tcp.port==9090,omnibuf \
  -o omnibuf.schema_path:fixtures/schema.json \
  -r fixtures/raw_tcp.pcapng -Y omnibuf -V
```

```text
[2 Reassembled TCP Segments (30 bytes): #4(10), #6(20)]
OmniBuf (30 bytes)
    Frame #1 (flags=0x00, 25B)
        Envelope Flags: 0x00
        Envelope Length: 25
        [Message Type: demo.v1.PeerUpdate]
        #1 router: "fra-core-01"
        #2 state: PEER_STATE_ESTABLISHED (1)
        #3 delta: -2
        #4 active: true
        #5 location: demo.v1.Location {1 field}
            #1 city: "FRA"
```

Passing `--no-duplicate-keys` with `-T json` turns repeated fields into clean JSON arrays you can pipe straight into jq:

```sh
tshark -X lua_script:omnibuf.lua -r fixtures/connect_stream.pcapng -Y omnibuf -T json --no-duplicate-keys \
  | jq '.[]._source.layers.omnibuf'
```

*(Bonus CI lesson: modern Ubuntu ships a strict AppArmor profile for tshark that blocks reading files outside /tmp, so GitHub Actions needs a two-line override in `/etc/apparmor.d/local/tshark` before running tshark against workspace fixtures.)*

## Try It in 30 Seconds

You can test the dissector against a hosted sample capture right now, or see the full inspection guide (Browser DevTools, mitmproxy, and Wireshark) at [omnibuf.com/tooling](https://omnibuf.com/tooling#inspecting-traffic):

```sh
curl -fsSLO https://omnibuf.com/sample.pcapng
curl -fsSLO https://raw.githubusercontent.com/omnibuf/omnibuf-wireshark/main/omnibuf.lua
curl -fsSLO https://raw.githubusercontent.com/omnibuf/omnibuf-wireshark/main/omnibuf_wire.lua
tshark -X lua_script:omnibuf.lua -r sample.pcapng -Y omnibuf -V
```

[TODO: add screenshot/GIF of schemaless Protobuf vs. OmniBuf side by side in Wireshark.]
