---
categories: ["article", "engineering"]
tags: ["protobuf", "omnibuf", "wire-format", "debugging", "serialization"]
keywords: ["self-describing wire format", "protobuf wire types", "omnibuf field 0", "schemaless decoding"]
date: "2026-12-29T10:00:00Z"
description: "Why Protobuf's 6 wire types force schemaless decoders to guess, and how 16 explicit wire types plus optional Field #0 metadata make raw binary packets readable."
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

I've been talking a lot about [OmniBuf](https://omnibuf.com) lately with my posts so it should come as no surprise that this post is, again, about OmniBuf.

One of the biggest frustrations that I have with Protobuf is at just how opaque it is. Sure, it's a binary format, but even with specialized tooling, you still need the original schema to know how to decode values.

TODO: intro to grabbing a raw Protobuf payload (e.g. from Kafka or a packet capture) and running `protoscope` on it.

```bash
$ protoscope packet.pb
1: 1          # bool, uint, sint, or enum?
2: 3          # +3 uint or -2 sint?
3: {"FRA"}    # string, bytes, or sub-message?
4: "\x0a\x14" # bytes, string, or packed array?
```

Yep, that's the best we get without the original Protobuf schema. This is often extremely frustrating when you're in this situation. If this were a JSON message you can just... look at it. With Protobuf (or any binary format) it isn't so easy. So why is Protobuf like this, anyway?

## Why Protobuf is so opaque

Protobuf seems to have prioritized wire size above all other requirements. If both server and client have the schema, why would we add "extra" information?

TODO: explain Protobuf's 3-bit wire type in every field tag (only 4 active wire types since start-group/end-group are deprecated) and how almost every field collapses into `VARINT` or `LEN`.

| Wire Type | Code | Possible Protobuf Types | Example Ambiguity |
| :--- | ---: | :--- | :--- |
| VARINT | 0 | bool, int32, int64, uint32, uint64, sint32, sint64, enum | `3` could be +3 (uint) or -2 (ZigZag sint) |
| I64 | 1 | fixed64, sfixed64, double | 8 bytes could be an integer or a double |
| LEN | 2 | string, bytes, message, map, packed repeated | `"\x0a\x14"` could be bytes, a sub-message, or `[10, 20]` |
| I32 | 5 | fixed32, sfixed32, float | 4 bytes could be an integer or a float |

TODO: sentence summing this up and enumerating that negative numbers, zigzag, etc. could actively give you the wrong number, which is worse than being opaque, it could be actively misleading.

A schemaless tool has no reliable way to tell them apart, so protobuf will continue outputting some garbage values until you give it the schema.

## Expanding to 16 Explicit Wire Types

TODO: explain why 4 bits (16 wire types) instead of 3 (too cramped, 8 values) or 5 (eats too much of 1-byte tag, 32 values). Notes to hit:
- `WireBoolFalse` (2) and `WireBoolTrue` (3) encode booleans in 0 payload bytes
- signed (`WireSint`) vs unsigned (`WireUint`) stop colliding
- strings, bytes, arrays, maps, nested messages each get their own code
- `WireExtended` (15) reserved for future extensions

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

TODO: intro to running `omnibuf -c` on the same 4-field message (`active=true, delta=-2, city="FRA", peers=[10, 20]`) with no `.proto` file.

```bash
$ omnibuf -c packet.obuf
{"field_1": true, "field_2": -2, "field_3": "FRA", "field_4": [10, 20]}
```

## Side-by-Side Byte Layout

{{< figure src="wire-types-comparison.svg" alt="Side-by-side wire byte layout of a 4-field message in Protobuf (13 bytes) versus OmniBuf (14 bytes)" >}}

TODO: walk through the bytes in the SVG (Protobuf 13B vs OmniBuf 14B):
- `#1`: Protobuf `08 01` (2B) vs OmniBuf `27` (1B, `WireBoolTrue` saves 1B)
- `#2`: Protobuf `10 03` (2B) vs OmniBuf `43 07` (2B, `WireSint` = -2)
- `#3`: Protobuf `1a 03 46 52 41` (5B) vs OmniBuf `75 07 46 52 41` (5B, `WireString` = "FRA")
- `#4`: Protobuf `22 02 0a 14` (4B) vs OmniBuf `9b 09 00 05 15 29` (6B, `WireArray<Uint>`: `09`=len, `00`=`WireUint`, `05`=count, `15 29`=`[10, 20]`)

## Length-Prefixed Sub-Messages

TODO: explain why `WireSubMsg` (code 12) has a Prefix-Varint byte length:
- Primary reason: schemaless readers and schema-aware decoders skipping Field #0 or unknown nested structs can jump over blobs in O(1) by adding the length to the offset without parsing inside
- Side benefit: single-pass encoding (reserve a 2-byte length slot for up to 16,383 bytes, write nested fields straight to the buffer, backpatch the length when done, no upfront `Size()` pass)

## Optional Field #0 (`SchemaMeta`)

TODO: explain how Field #0 recovers human-readable field names (`"active"` vs `"field_1"`):
- Reserved Field #0 (tag `0x19`, always a `WireSubMsg`) inside the message instead of a separate outer envelope header
- Stores `SchemaMeta` (`map<uint32, string>` for field numbers -> names, plus `map<uint32, SchemaMeta>` for nested structs)
- Optional per message: omit on hot RPCs, enable for logs/debug captures
- Arrays of structs share one Field #0 table at the parent level (smaller than JSON/MessagePack repeating keys on every item)
- Because it's a normal `WireSubMsg`, schema-aware decoders skip it in one jump

```bash
$ omnibuf -c packet-field0.obuf
{"active": true, "delta": -2, "city": "FRA", "peers": [10, 20]}
```

## The Tradeoff

TODO: real cost of 4-bit wire types + grounded ending:
- 1-byte tags only cover field numbers `1..7` (Protobuf fits `1..15`)
- Fields `8..1023` need a 2-byte tag
- Adds a few bytes per packet on messages with higher field numbers
- Optional hook into what's next (e.g. Prefix-Varint vs LEB128)
