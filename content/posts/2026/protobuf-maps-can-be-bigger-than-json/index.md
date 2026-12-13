---
categories: ["article", "engineering"]
tags: ["protobuf", "omnibuf", "serialization", "wire-format", "performance"]
keywords: ["protobuf map encoding", "protobuf wire format", "binary serialization", "omnibuf"]
date: "2026-12-15T10:00:00Z"
description: "Protobuf doesn't have a map wire type. Every map<K, V> desugars into a repeated list of synthetic entry messages that adds 4 bytes of framing to every kv pair."
cover: "cover.svg"
images: ["/posts/protobuf-maps-can-be-bigger-than-json/cover.svg"]
linktitle: ""
title: "Protobuf maps can be bigger than JSON"
slug: "protobuf-maps-can-be-bigger-than-json"
type: "posts"
devtoSkip: true
canonical_url: https://kmcd.dev/posts/protobuf-maps-can-be-bigger-than-json/
---

You may not know this, but the Protobuf binary encoding doesn't actually support maps. Well, it does, kind of, through some sugaring and de-sugaring magic one layer up from the encoding. Maps were added a long time after Protobuf was established, with the release of proto3. To avoid changing the wire format, Protobuf libraries [convert `map<K, V>` into a repeated message](https://protobuf.dev/programming-guides/proto3/#backwards) with a `key` field and a `value` field. So a map that looks like this:

```protobuf
message LatencyTable {
  map<string, uint32> rtt_ms = 1;
}
```

Actually looks more like this on the wire:

```protobuf
message LatencyTable {
  message RttMsEntry {
    string key = 1;
    uint32 value = 2;
  }
  repeated RttMsEntry rtt_ms = 1;
}
```

Google went this route so proto2 libraries wouldn't immediately explode when seeing maps for the first time, because on the wire maps just looked like a list of entry messages. This was seen as a very real problem because Protobuf decoders have to decode every part of the message, introducing a new type to the wire encoding would always be a breaking change. At the time, the map-as-a-list technique was seen as a decent tradeoff. But now, I think it's a wart that will be very hard to remove. Worse though, it actually makes maps pretty inefficient on the wire due to the extra submessage wrapping that has to happen for each map entry.

Let's use a 5-entry `map<string, uint32>` as an example:

```json
{"fra": 12, "ams": 8, "iad": 24, "nrt": 95, "syd": 142}
```

{{< diagram >}}
{{< image src="map-wire-comparison.svg" class="center" inline="true" >}}
{{< /diagram >}}

Using Protobuf, those five entries are encoded as 46 bytes on the wire with 20 bytes being map-specific framing. Fun fact: this is actually the exact same size as the JSON version with the whitespace removed. In [OmniBuf](https://omnibuf.com/), the same map is 31 bytes.

But wire size isn't the only reason that this setup isn't ideal. The decoder also has to parse every map entry like a nested message (because it is one). It's also impossible to perform some optimizations. Typically, it's useful to have a count of items up-front when decoding a list or map so that we can pre-allocate exactly the amount of bytes needed, or pull an appropriately sized list or map from a pool. But Protobuf maps (and lists) don't have an entry count as part of the wire data, so that optimization is not possible without two passes through the data.

For normal structs with scalar fields, OmniBuf payloads are usually a bit larger than Protobuf. But OmniBuf clearly wins on wire byte size for maps and arrays. OmniBuf maps work by writing a header containing the field tag, byte length, key type, value type, and entry count before the map, which is typically 5 bytes long in total (but can be more because of the var in varints). Following that, all of the key/value pairs are written back to back as raw values with no per-entry field tags, since we already know the types. And the entry count. This kind of structure works well for a decoder because it can pre-allocate the map in memory at the start and completely avoid the need to grow it. It also reduces conditional branches by knowing the types up-front and not having to use general-purpose code for parsing messages. These are small improvements but they add up to a much more performant decoder.

## What happens at field 16?

In Protobuf, field numbers under 16 are special because they can fit into a single byte. Field 16 and up take 2 bytes.

With a map, that field tag gets written on *every single entry*. And maps like `labels` or `metadata` get added to existing messages all the time, so they end up at field 16+ pretty often. If you have 1,000 entries in a map at field 16 instead of field 1, Protobuf adds 1,000 extra bytes to the message. OmniBuf gets out of this scaling issue by only writing the field tag once in the map header, so it's just 1 extra byte total.

## Scaling up and adding compression

I've been advised that compression makes wire size "not an issue" for text and binary formats. While compression saves bytes on the wire, it does come at a CPU performance cost. Even when you do compress, it doesn't make up for Protobuf's per-entry framing overhead.

I put together a small Go benchmark ([benchmarks/map_test.go](https://github.com/sudorandom/kmcd.dev/blob/main/content/posts/2026/protobuf-maps-can-be-bigger-than-json/benchmarks/map_test.go)) comparing minified JSON, canonical Protobuf wire format, and `omnibuf-go` (all with sorted keys so key order doesn't unintionally skew compression results). Here is a 1,000-entry `map<string, uint32>` of server latencies (1–250 ms):

{{< tabs >}}
{{< tab name="Raw" >}}
{{< chart sort="asc" unit="B" >}}
{
  "type": "bar",
  "data": {
    "labels": ["OmniBuf (#1)", "OmniBuf (#16)", "Protobuf (#1)", "JSON", "Protobuf (#16)"],
    "datasets": [
      {
        "label": "Bytes",
        "data": [9488, 9489, 13481, 13557, 14481],
        "backgroundColor": [
          "rgba(0, 168, 150, 0.88)",
          "rgba(45, 212, 191, 0.72)",
          "rgba(255, 107, 74, 0.85)",
          "rgba(251, 191, 36, 0.85)",
          "rgba(239, 68, 68, 0.90)"
        ],
        "borderWidth": 0
      }
    ]
  },
  "options": {
    "indexAxis": "y",
    "plugins": {
      "title": { "display": true, "text": "1,000-entry map<string, uint32>: Raw (bytes)" },
      "legend": { "display": false }
    },
    "scales": { "x": { "min": 0 } }
  }
}
{{< /chart >}}
{{< /tab >}}
{{< tab name="Gzip (-9)" >}}
{{< chart sort="asc" unit="B" >}}
{
  "type": "bar",
  "data": {
    "labels": ["OmniBuf (#1)", "OmniBuf (#16)", "JSON", "Protobuf (#1)", "Protobuf (#16)"],
    "datasets": [
      {
        "label": "Bytes",
        "data": [3096, 3098, 3831, 3935, 3966],
        "backgroundColor": [
          "rgba(0, 168, 150, 0.88)",
          "rgba(45, 212, 191, 0.72)",
          "rgba(251, 191, 36, 0.85)",
          "rgba(255, 107, 74, 0.85)",
          "rgba(239, 68, 68, 0.90)"
        ],
        "borderWidth": 0
      }
    ]
  },
  "options": {
    "indexAxis": "y",
    "plugins": {
      "title": { "display": true, "text": "1,000-entry map<string, uint32>: Gzip -9 (bytes)" },
      "legend": { "display": false }
    },
    "scales": { "x": { "min": 0 } }
  }
}
{{< /chart >}}
{{< /tab >}}
{{< tab name="Zstd" >}}
{{< chart sort="asc" unit="B" >}}
{
  "type": "bar",
  "data": {
    "labels": ["OmniBuf (#1)", "OmniBuf (#16)", "JSON", "Protobuf (#1)", "Protobuf (#16)"],
    "datasets": [
      {
        "label": "Bytes",
        "data": [3056, 3056, 3923, 4101, 4225],
        "backgroundColor": [
          "rgba(0, 168, 150, 0.88)",
          "rgba(45, 212, 191, 0.72)",
          "rgba(251, 191, 36, 0.85)",
          "rgba(255, 107, 74, 0.85)",
          "rgba(239, 68, 68, 0.90)"
        ],
        "borderWidth": 0
      }
    ]
  },
  "options": {
    "indexAxis": "y",
    "plugins": {
      "title": { "display": true, "text": "1,000-entry map<string, uint32>: Zstd (bytes)" },
      "legend": { "display": false }
    },
    "scales": { "x": { "min": 0 } }
  }
}
{{< /chart >}}
{{< /tab >}}
{{< /tabs >}}

<details>
<summary><b>Show wire size table (50, 250, and 1,000 entries)</b></summary>

| Entries | Format | Raw | Gzip (`-9`) | Zstd (default) |
| :--- | :--- | ---: | ---: | ---: |
| **50** | JSON | 681 B | 282 B | 299 B |
| | Protobuf (`#1`) | 675 B | 320 B | 321 B |
| | Protobuf (`#16`) | 725 B | 316 B | 318 B |
| | OmniBuf (`#1`) | **481 B** | **277 B** | **290 B** |
| | OmniBuf (`#16`) | 482 B | 278 B | 292 B |
| **250** | JSON | 3,388 B | 1,029 B | 1,058 B |
| | Protobuf (`#1`) | 3,366 B | 1,106 B | 1,094 B |
| | Protobuf (`#16`) | 3,616 B | 1,110 B | 1,113 B |
| | OmniBuf (`#1`) | **2,373 B** | 901 B | **873 B** |
| | OmniBuf (`#16`) | 2,374 B | **900 B** | 875 B |
| **1,000** | JSON | 13,557 B | 3,831 B | 3,923 B |
| | Protobuf (`#1`) | 13,481 B | 3,935 B | 4,101 B |
| | Protobuf (`#16`) | 14,481 B | 3,966 B | 4,225 B |
| | OmniBuf (`#1`) | **9,488 B** | **3,096 B** | **3,056 B** |
| | OmniBuf (`#16`) | 9,489 B | 3,098 B | **3,056 B** |

</details>

When the map is using field `#1`, raw Protobuf barely beats minified JSON and actually loses to JSON once you turn on gzip or zstd. When the map uses field `#16` for the map, Protobuf is nearly a kilobyte larger than minified JSON even before compression. Yes... Binary Protobuf can be less compact than human-readable JSON.

It's a similar story for `map<string, string>`, which is probably the most common map type in real services (labels, tags, HTTP headers). Here is a 1,000-entry label map:

{{< tabs >}}
{{< tab name="Raw" >}}
{{< chart sort="asc" unit="B" >}}
{
  "type": "bar",
  "data": {
    "labels": ["OmniBuf (#1)", "OmniBuf (#16)", "Protobuf (#1)", "JSON", "Protobuf (#16)"],
    "datasets": [
      {
        "label": "Bytes",
        "data": [26100, 26101, 30091, 30092, 31091],
        "backgroundColor": [
          "rgba(0, 168, 150, 0.88)",
          "rgba(45, 212, 191, 0.72)",
          "rgba(255, 107, 74, 0.85)",
          "rgba(251, 191, 36, 0.85)",
          "rgba(239, 68, 68, 0.90)"
        ],
        "borderWidth": 0
      }
    ]
  },
  "options": {
    "indexAxis": "y",
    "plugins": {
      "title": { "display": true, "text": "1,000-entry map<string, string>: Raw (bytes)" },
      "legend": { "display": false }
    },
    "scales": { "x": { "min": 0 } }
  }
}
{{< /chart >}}
{{< /tab >}}
{{< tab name="Gzip (-9)" >}}
{{< chart sort="asc" unit="B" >}}
{
  "type": "bar",
  "data": {
    "labels": ["OmniBuf (#1)", "OmniBuf (#16)", "JSON", "Protobuf (#1)", "Protobuf (#16)"],
    "datasets": [
      {
        "label": "Bytes",
        "data": [5460, 5460, 5564, 6066, 6091],
        "backgroundColor": [
          "rgba(0, 168, 150, 0.88)",
          "rgba(45, 212, 191, 0.72)",
          "rgba(251, 191, 36, 0.85)",
          "rgba(255, 107, 74, 0.85)",
          "rgba(239, 68, 68, 0.90)"
        ],
        "borderWidth": 0
      }
    ]
  },
  "options": {
    "indexAxis": "y",
    "plugins": {
      "title": { "display": true, "text": "1,000-entry map<string, string>: Gzip -9 (bytes)" },
      "legend": { "display": false }
    },
    "scales": { "x": { "min": 0 } }
  }
}
{{< /chart >}}
{{< /tab >}}
{{< tab name="Zstd" >}}
{{< chart sort="asc" unit="B" >}}
{
  "type": "bar",
  "data": {
    "labels": ["OmniBuf (#1)", "OmniBuf (#16)", "Protobuf (#1)", "JSON", "Protobuf (#16)"],
    "datasets": [
      {
        "label": "Bytes",
        "data": [5593, 5593, 5966, 6290, 6298],
        "backgroundColor": [
          "rgba(0, 168, 150, 0.88)",
          "rgba(45, 212, 191, 0.72)",
          "rgba(255, 107, 74, 0.85)",
          "rgba(251, 191, 36, 0.85)",
          "rgba(239, 68, 68, 0.90)"
        ],
        "borderWidth": 0
      }
    ]
  },
  "options": {
    "indexAxis": "y",
    "plugins": {
      "title": { "display": true, "text": "1,000-entry map<string, string>: Zstd (bytes)" },
      "legend": { "display": false }
    },
    "scales": { "x": { "min": 0 } }
  }
}
{{< /chart >}}
{{< /tab >}}
{{< /tabs >}}

<details>
<summary><b>Show wire size table (50, 250, and 1,000 entries)</b></summary>

| Entries | Format | Raw | Gzip (`-9`) | Zstd (default) |
| :--- | :--- | ---: | ---: | ---: |
| **50** | JSON | 1,510 B | **392 B** | 411 B |
| | Protobuf (`#1`) | 1,509 B | 447 B | 438 B |
| | Protobuf (`#16`) | 1,559 B | 456 B | 448 B |
| | OmniBuf (`#1`) | **1,315 B** | 395 B | **405 B** |
| | OmniBuf (`#16`) | 1,316 B | 396 B | 408 B |
| **250** | JSON | 7,506 B | 1,493 B | 1,644 B |
| | Protobuf (`#1`) | 7,505 B | 1,630 B | 1,525 B |
| | Protobuf (`#16`) | 7,755 B | 1,648 B | 1,590 B |
| | OmniBuf (`#1`) | **6,512 B** | **1,471 B** | **1,500 B** |
| | OmniBuf (`#16`) | 6,513 B | 1,472 B | **1,500 B** |
| **1,000** | JSON | 30,092 B | 5,564 B | 6,290 B |
| | Protobuf (`#1`) | 30,091 B | 6,066 B | 5,966 B |
| | Protobuf (`#16`) | 31,091 B | 6,091 B | 6,298 B |
| | OmniBuf (`#1`) | **26,100 B** | **5,460 B** | **5,593 B** |
| | OmniBuf (`#16`) | 26,101 B | **5,460 B** | **5,593 B** |

</details>

When the map is at field `#1`, Protobuf and minified JSON are effectively the same, being only 1 byte apart in size. Switch the map to use field `#16` and Protobuf ends up 1 KB larger than JSON raw, and larger after gzip and zstd too. Yikes.

Even after compression, OmniBuf stays the smallest because it isn't repeating per-entry tags and varying length bytes that get in the way of the compressor. I'm really happy with this aspect of OmniBuf. Having actual support for serializing maps has lead to some reasonable wire size and CPU optimizations, so it's faster and (in this case) more compact than Protobuf and many other similar binary formats.

Thanks for reading. If you want to learn more about OmniBuf, check out [omnibuf.com](https://omnibuf.com/)!
