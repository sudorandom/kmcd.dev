---
categories: ["article"]
tags: ["protobuf", "grpc", "api", "microservices", "datapipelines", "connectrpc", "golang", "typescript", "architecture"]
keywords: ["protobuf unknown fields", "schema evolution", "api gateway", "data preservation", "forward compatibility", "proto3"]
date: "2026-04-16"
description: "How Protobuf preserves unknown fields on the wire, how it compares to JSON, and why forward compatibility matters for proxies and middleware."
cover: "cover.svg"
images: ["/posts/protobuf-unknown-fields/cover.svg"]
featuredalt: ""
featuredpath: "date"
linktitle: ""
title: "Unknown Fields in Protobuf"
slug: "protobuf-unknown-fields"
type: "posts"
devtoId: 1797652
devtoPublished: false
devtoSkip: false
canonical_url: https://kmcd.dev/posts/protobuf-unknown-fields/
mastodonID: "112277337082054030"
---

{{< disclaimer >}}
This article was originally published in March 2024. It was republished in April 2026 after some significant editing and modernization.
{{< /disclaimer >}}

[Protobuf](https://protobuf.dev/programming-guides/proto3/) has a neat feature called [**unknown fields**](https://protobuf.dev/programming-guides/proto3/#unknowns) that quietly keeps distributed systems from falling apart mid-deploy. Most people don't think about them until a proxy mysteriously preserves a field it has never heard of, or a JSON gateway mysteriously wipes one out.

## What are Protobuf unknown fields?

Your `.proto` file tells your code which fields to expect and what types they are. Eventually, some newer service starts sending a field that isn't in your copy of the `.proto` file yet.

On the wire, that shows up as a **field number and wire type that exist in the binary payload, even though your local schema doesn't define them**. Protobuf calls those **unknown fields**. The parser doesn't blow up or drop the bytes on the floor; it just tucks them aside. That gives you **forward compatibility**: an older binary can decode a message from a newer schema, read what it understands, and pass the rest along intact.

## Preserving unknown data

Here is the part that actually makes this useful in production. Take a message with unknown fields, pass it through an older service, and serialize it again. By default, Protobuf writes the unknown fields right back onto the wire next to the known ones. An out-of-date hop in the middle of your request path won't accidentally erase data set by a newer service.

The exact same thing works if you persist the raw binary Protobuf bytes somewhere and load them back later. As long as the payload stays in binary Protobuf format, those unknown fields come along for the ride.

> **Historical Note:** Proto3 actually broke this at first! Early versions of proto3 tried to simplify the spec by stripping out several proto2 features, and dropping unknown fields was one of them. Real-world production systems hated that, so Google walked it back in v3.5. Same story with the `optional` keyword: proto3 removed it, developers immediately hit the pain of not knowing whether a field was unset or literally zero (which leads straight to [a classic programming mistake](https://en.wikipedia.org/wiki/Null_Island)), and proto3 quietly brought `optional` back in v3.15.

## Comparison to JSON

Picture a pretty common rollout: the backend adds a new `email` field to a user object, and the frontend hasn't deployed the update yet.

The trouble in JSON systems isn't JSON itself. It's **typed deserialization**. Say the backend sends this payload:

```json
{
  "user": {
    "id": "0edc0903-9e31-47be-adad-1dfc434ca2d3",
    "name": "Bob",
    "email": "bob@example.com"
  }
}
```

Now the older frontend decodes it into a typed class:

```typescript
class User {
  id: string;
  name: string;
}
```

The moment that payload gets mapped into `User`, `email` gets dropped on the floor. Send the object back to the server later and you get:

```json
{
  "user": {
    "id": "0edc0903-9e31-47be-adad-1dfc434ca2d3",
    "name": "Bob"
  }
}
```

Just like that, Bob's email is gone, purely because the frontend was one version behind.

## Protobuf behavior

Run that exact same scenario with Protobuf and you get a much happier result. Even though the frontend schema has no idea what `email` is, the library keeps the raw bytes stashed internally:

```typescript
Symbol(@bufbuild/protobuf/unknown-fields): [
  {0: {no:3, wire_type:2, data: Uint8Array(14)}}
]
```

*(Note: That `Symbol` layout is specific to how `@bufbuild/protobuf` stores unknown fields under the hood. Other JS/TS generators expose them a bit differently, though the idea is the same.)*

All the runtime needs are three tiny facts: `no: 3` is the field number (`email`), `wire_type: 2` says it is length-delimited (which covers strings), and `data` holds the raw encoded bytes.

Re-encode that message and send it back out, and you get:

```text
1:LEN {"0edc0903-9e31-47be-adad-1dfc434ca2d3"}
2:LEN {"Bob"}
3:LEN {"bob@example.com"}
```

The frontend didn't know the field's name or even what it meant, and it still survived the round trip untouched.

## Why we can't "guess" the type

You might wonder why a Protobuf library can't just peek at those raw bytes and figure out what type the unknown field is. The catch is that Protobuf only has a tiny handful of **wire types**, and each one gets shared across a bunch of different high-level types:

| Wire Type | Meaning | Used for... |
| :--- | :--- | :--- |
| `0` | Varint | `int32`, `int64`, `uint32`, `uint64`, `sint32`, `sint64`, `bool`, `enum` |
| `1` | 64-bit | `fixed64`, `sfixed64`, `double` |
| `2` | Length-delimited | `string`, `bytes`, embedded messages, packed repeated fields |
| `5` | 32-bit | `fixed32`, `sfixed32`, `float` |

Spot an unknown field with **Wire Type 0**, and you have no clue whether those bits mean the number `150`, the boolean `true`, or some enum value.

**Wire Type 2** is even trickier. Those bytes could be a `string`, a raw `bytes` buffer, or a nested sub-message. Try parsing a plain string as an embedded message and you'll either get gibberish or a parse error. So the binary wire format gives you just enough framing to *preserve* unknown data safely, while the `.proto` schema is still required to actually *understand* it.

## The middleware advantage

Where unknown fields really earn their keep is in internal, middleware-heavy architectures. Say an API gateway only cares about `id` for routing, a logging service only reads `trace_id`, and some downstream service understands the full schema with all the latest fields.

Those middle services can unmarshal the message with an older schema, grab the one field they care about, and forward the whole thing on unchanged. Nobody has to coordinate lockstep deploys across five proxies every time an upstream team adds a new field.

## Observability: a signal for upgrades

There is a nice bonus here, too. Whenever an API gateway or downstream service sees unknown fields show up in incoming traffic, that is a dead giveaway that a client or upstream service is talking with a newer schema than it is.

Log a counter whenever that happens and you get free upgrade telemetry. You can watch new features roll out across your fleet, fire an alert if something looks off, or finally track down that one dusty legacy service nobody remembered to upgrade six months ago.

## A note on JSON serialization and object re-use

There are two easy ways to accidentally lose unknown fields, and both of them bite people in real codebases.

First, unknown field preservation only works in **binary Protobuf**. Convert a message to JSON (with `protojson` in Go or `toJson` in TypeScript) and all unknown fields vanish on the spot. The reverse direction is even stricter in many libraries: Go's `protojson.Unmarshal` will flat-out error on unknown JSON fields unless you explicitly pass `DiscardUnknown: true`. JSON doesn't have field numbers or wire types, so there is nowhere safe to park data the schema doesn't know about.

Second, you have to re-serialize the *exact same* message object. If your code decodes an incoming message, pulls out the known fields, and copies them into a freshly constructed object to send downstream, the unknown fields stay stuck on the original object and never leave the function. Pretty easy mistake to make if you have a mapping layer in the middle.

## Databases and security

Unknown fields sound super clean on paper, right up until they run into databases and public security boundaries.

Start with databases. If a service decodes a Protobuf message and writes its fields into normal relational database columns, any unknown fields are gone immediately. Postgres doesn't have a magic column for data your table schema has never heard of. The only way to round-trip unknown fields through a database is to store the entire serialized binary Protobuf message as a BLOB. Some teams do that, and honestly, blindly saving bytes you haven't validated and can't even read should make you at least a little nervous.

That leads straight into the security problem. Unknown fields are awesome inside trusted internal pipelines, where you control both ends. Take them from the open internet, though, and it is a completely different game. An attacker can stuff unvalidated data into unknown field numbers and slip right past validation logic that only inspects known fields. Older internal services will then happily unmarshal, store, and forward that junk downstream like nothing happened.

That data smuggling risk is why you want to strip unknown fields at the edge. API gateways and ingress proxies should explicitly discard unknown fields before traffic ever touches your internal microservices. Keep unknown fields for trusted internal plumbing where they save you from coordinated deploys, and throw them out at the front door.
