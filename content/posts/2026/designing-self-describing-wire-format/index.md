---
categories: ["article", "engineering"]
tags: ["protobuf", "omnibuf", "wire-format", "debugging", "serialization"]
keywords: ["self-describing wire format", "protobuf wire types", "omnibuf field 0", "schemaless decoding"]
date: "2026-12-29T10:00:00Z"
description: "Why decoding Protobuf without a schema involves so much guesswork, and how OmniBuf's 16 wire types and optional Field #0 metadata help."
cover: "cover.svg"
images: ["/posts/designing-self-describing-wire-format/cover.svg"]
linktitle: ""
title: "Designing a Self-Describing Wire Format"
slug: "designing-self-describing-wire-format"
type: "posts"
devtoSkip: true
canonical_url: https://kmcd.dev/posts/designing-self-describing-wire-format/
draft: true
---

I've been talking a lot about [OmniBuf](https://omnibuf.com) lately, so it should come as no surprise that this post is, again, about OmniBuf.

While digging into Protobuf and other binary formats, I found myself getting increasingly frustrated with Protobuf. There are so many things I like about it, but there are also problems that have been around for years. I suspect some of these problems just aren't particularly painful if you work at Google.

Some of these problems have been solved by others, like the Buf CLI and BSR addressing the abysmal `protoc` UX and lack of built-in dependency management. But some of the things that frustrate me are baked into the Protobuf binary format itself.

One of those things is how difficult it is to look at a Protobuf message without having the original schema. At Google, where everything lives in a monorepo, I imagine finding the right `.proto` file is relatively straightforward. Outside of Google, you might be looking at traffic from a service owned by another team, using a schema that lives in a repository you don't even have access to.

Even with specialized tooling like [Protoscope](https://github.com/protocolbuffers/protoscope), this is about as much information as you can expect to get out of a packet without its schema:

```text
1: 1          # bool, int, uint, sint, or enum?
2: 3          # +3 uint or -2 sint?
3: {"FRA"}    # string or bytes?
4: {`0a14`}   # bytes, string, or packed array?
```

Yep, that's about it. If this were a JSON message you could just... look at it.

So why is Protobuf like this, anyway?

## Why Protobuf is so opaque

Protobuf tries pretty hard not to send information that both sides already have. If both the server and client have the schema, why would we waste bytes telling the client that a particular field is a string?

Protobuf saves space by having a much smaller set of wire types than the types you can use in a `.proto` file. Every field tag has a 3-bit wire type, which only allows for 8 possible values. Since start-group and end-group (`SGROUP` and `EGROUP`) are deprecated and two numbers aren't used at all, there are really only 4 wire types you'd expect to encounter in a modern Protobuf schema.

Most of the types in a `.proto` file fall under `VARINT` or `LEN`.

| Wire Type | Code | Possible Protobuf Types | Example Ambiguity |
| :--- | ---: | :--- | :--- |
| VARINT | 0 | bool, int32, int64, uint32, uint64, sint32, sint64, enum | `3` could be +3 (uint) or -2 (ZigZag sint) |
| I64 | 1 | fixed64, sfixed64, double | 8 bytes could be an integer or a double |
| LEN | 2 | string, bytes, message, map, packed repeated | `"\x0a\x14"` could be raw bytes or `[10, 20]` |
| I32 | 5 | fixed32, sfixed32, float | 4 bytes could be an integer or a float |

Imagine debugging a problem with field #2 from the example above. You see a 3 in the packet capture when the application actually sent -2. Have fun debugging that one without the `.proto` file.

Protoscope can't know that it needs to undo the ZigZag encoding. The information it needs simply isn't there. Depending on the schema, that `3` on the wire could be `3`, `-2`, an enum value, or even `true`.

I wanted to see how many of these problems I could fix without making the packets significantly larger.

## What can we do with one more bit?

I ended up going with 4 bits for the wire type in OmniBuf. With 3 bits I couldn't fit all the types I wanted, and with 5 bits I'd have very little room left for the field number in a single-byte tag.

So what can we fit into 16 wire types?

| Code | Wire Type | Payload |
| ---: | :--- | :--- |
| 0 | WireUint | Unsigned Prefix-Varint |
| 1 | WireSint | ZigZag signed Prefix-Varint |
| 2 | WireBoolFalse | 0 bytes (false encoded in the tag) |
| 3 | WireBoolTrue | 0 bytes (true encoded in the tag) |
| 4 | WireFixed32 | 4 bytes unsigned little-endian |
| 5 | WireFixed64 | 8 bytes unsigned little-endian |
| 6 | WireSfixed32 | 4 bytes signed little-endian |
| 7 | WireSfixed64 | 8 bytes signed little-endian |
| 8 | WireFloat32 | 4 bytes IEEE-754 little-endian |
| 9 | WireFloat64 | 8 bytes IEEE-754 little-endian |
| 10 | WireString | Length-prefixed strict UTF-8 |
| 11 | WireBytes | Length-prefixed raw bytes |
| 12 | WireSubMsg | Length-prefixed nested message |
| 13 | WireArray | Length, element wire type, count, elements |
| 14 | WireMap | Length, key type, value type, count, entries |
| 15 | WireExtended | Length, subtype byte, payload |

Look at wire types 2 and 3. I used two of my precious wire types just for booleans, which means I can encode the whole field in the tag. This doesn't work for booleans in arrays or maps, though. Those still need a byte per value.

I also wanted to get away from treating arrays and maps as special cases of other wire types. A map in Protobuf is encoded as a repeated message with a key and a value field. In OmniBuf, a map is just a map.

Remember that packet from the Protoscope example? Here's the OmniBuf equivalent, again without giving the CLI a `.proto` file:

```bash
$ omnibuf -c packet.obuf
{"field_1": true, "field_2": -2, "field_3": "FRA", "field_4": [10, 20]}
```

Hey, there's our -2!

## How much bigger is the packet?

{{< figure src="wire-types-comparison.svg" alt="Side-by-side wire byte layout of a 4-field message in Protobuf (13 bytes) versus OmniBuf (14 bytes)" >}}

All of this cost us a whopping one byte (13 bytes for Protobuf, 14 for OmniBuf).

Here's where those bytes went:

- Field #1 (`true`): `08 01` in Protobuf becomes `27` in OmniBuf. We actually saved a byte here.
- Field #2 (`-2`): `10 03` becomes `43 07`. Both are two bytes, but now we know it's a signed integer.
- Field #3 (`"FRA"`): `1a 03 46 52 41` becomes `75 07 46 52 41`. Both are five bytes.
- Field #4 (`[10, 20]`): `22 02 0a 14` becomes `9b 09 00 05 15 29`. This is where we added two bytes.

The array is probably worth looking at a little closer.

```text
9b    Field #4, WireArray
09    Byte length (4)
00    Element wire type (WireUint)
05    Number of elements (2)
15    10
29    20
```

Regardless of how many integers are in the array, I only need to encode the element wire type once.

The fact that we have both the byte length and element count might seem redundant, but they're useful for performance.

## Why do we need the byte length?

One thing I didn't want to lose from Protobuf was the ability to skip over a nested message without reading it.

Like Protobuf's `LEN`, OmniBuf's `WireSubMsg` starts with a byte length. I did the same thing for arrays and maps. If I'm looking for a field that comes after an array containing 10,000 nested messages, I really don't want to have to iterate over any of those messages to find it.

If I'm decoding the array into a Go slice, I can use the element count to allocate the slice. If I'm skipping the array, I don't even need to read the count.

## What about field names?

Okay, so what the heck is `field_3`? I know it's a string with the value `"FRA"`, but that could be an airport code, a data center, or any number of other things. Knowing that it's called `city` would help quite a bit.

Field numbers are one of the things I really like about Protobuf. I want to keep those.

Protobuf doesn't let you use field number 0. In OmniBuf, I've given it a job.

Field #0 is reserved for a message called `SchemaMeta`. It has a type name and two maps:

```proto
message SchemaMeta {
  string type_name = 1;
  map<uint32, string> fields = 2;
  map<uint32, SchemaMeta> children = 3;
}
```

The first map tells us what each field is called. The second lets us do the same thing for nested messages.

If we encode our example message with Field #0 included, we can do this:

```bash
$ omnibuf -c packet-field0.obuf
{"active": true, "delta": -2, "city": "FRA", "peers": [10, 20]}
```

Still no `.proto` file!

What's particularly nice about having the `children` map is that I don't have to put a copy of the metadata in every nested message. If I have an array of 10,000 objects, I can describe the field names of those objects once in the parent's Field #0.

With JSON or a MessagePack array of maps, those names would normally be repeated 10,000 times. Here the cost of storing the names is independent of the number of objects in the array.

Would I enable this for every RPC? Probably not. Both applications already have the field names, so I'd just be wasting bandwidth. I'd be much more inclined to include Field #0 when writing OmniBuf messages to disk. Who knows if I'll still have the original `.proto` files when I need to read them five years from now?

Field #0 is optional and is encoded as an ordinary length-prefixed `WireSubMsg` with the tag `0x19`. A schema-aware decoder that doesn't care about any of this can skip it just like any other unknown length-prefixed field.

I haven't embedded the entire original schema in the message. We still don't have things like enum names, validation rules, or `oneof` definitions. But for the purposes of looking at some binary data and figuring out what the heck is in it, I think this gets us pretty far.

## What did that extra bit cost me?

So, nothing is free. OmniBuf types use one extra bit to detail all of the wire types. Protobuf fits field numbers 1 through 15 into a single-byte tag. In OmniBuf, I only have field numbers 1 through 7 before the tag needs another byte.

| Field Numbers | Protobuf Tag Size | OmniBuf Tag Size |
| :--- | ---: | ---: |
| 1–7 | 1 byte | 1 byte |
| 8–15 | 1 byte | 2 bytes |
| 16–1,023 | 2 bytes | 2 bytes |
| 1,024–2,047 | 2 bytes | 4 bytes |

This means that if you're writing a new schema with OmniBuf in mind, you might want to give those first seven field numbers to the fields you expect to encode most often.

Of course, the 13-byte vs. 14-byte comparison from earlier was for a particularly small message with low field numbers. There are messages where the difference will be much larger, and there are messages where OmniBuf will end up smaller.

For me, being able to take an arbitrary packet and read the values in it is worth spending a few extra bytes. Especially after some of the experiences I've had trying to debug Protobuf.

If you're curious about OmniBuf, check out [omnibuf.com](https://omnibuf.com/) or [other articles that I've posted about it](/tags/omnibuf).
