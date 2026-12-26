---
categories: ["article"]
tags: ["protobuf", "grpc", "testing", "json"]
date: "2024-09-10T10:00:00Z"
description: "Converting JSON payloads into Protobuf schemas with json-to-proto: where automated conversion saves time and which edge cases need manual cleanup."
cover: "cover.jpg"
images: ["/posts/json-to-proto/cover.jpg"]
featuredalt: ""
featuredpath: "date"
linktitle: ""
title: "JSON to Protobuf Conversion"
slug: "json-to-proto"
type: "posts"
devtoSkip: true
canonical_url: https://kmcd.dev/posts/json-to-proto/
mastodonID: "113112700400869306"
---

{{< tip-box >}}
**Update:** I later built my own interactive JSON-to-Protobuf converter at [json-to-proto.kmcd.dev](https://json-to-proto.kmcd.dev/). Read the walkthrough in [From JSON to Protobuf](/posts/from-json-to-protobuf/).
{{< /tip-box >}}

Doing a big JSON-to-Protobuf migration by hand takes a lot of tedious typing. Most people are already used to JSON. Protobuf syntax takes a bit of practice, and manually rewriting dozens of big request and response objects gets old fast.

[JSON-to-Proto](https://json-to-proto.github.io/) is a small web tool that tries to help. Paste in a sample JSON payload and it outputs a `.proto` file. It works okay as a rough first draft when you are staring at a huge legacy JSON blob, or if you just want to see how JSON maps to Protobuf. The problem is that JSON doesn't have enough type info for any converter to produce a good schema on its own.

The tool is at [json-to-proto.github.io](https://json-to-proto.github.io/).

## Getting it right

One place I like to go for a typical REST API is the Swagger Petstore example at [petstore.swagger.io](https://petstore.swagger.io). It's the standard OpenAPI demo, so it has a mix of the kinds of fields you see in real REST APIs. Let's see what JSON-to-Proto does with a single "Pet" object from that API:

```json
{
  "id": 0,
  "category": {
    "id": 0,
    "name": "string"
  },
  "name": "doggie",
  "photoUrls": [
    "string"
  ],
  "tags": [
    {
      "id": 0,
      "name": "string"
    }
  ],
  "status": "available"
}
```

Paste that into the tool and you get this back:

```protobuf
syntax = "proto3";

message SomeMessage {

    message Category {
        uint32 id = 1;
        string name = 2;
    }

    message Tags {
        uint32 id = 1;
        string name = 2;
    }

    uint32 id = 1;
    Category category = 2;
    string name = 3;
    repeated string photo_urls = 4;
    repeated Tags tags = 5;
    string status = 6;
}
```

This is actually pretty decent. It renamed `photoUrls` to `photo_urls`, pulled `Category` and `Tags` into nested messages, and picked `uint32` for all the IDs. That `uint32` guess might be fine, or it might break the moment a real 64-bit ID shows up. Also `status` came out as a plain `string`, even though pet status is really a fixed set of values.

## What JSON can't express

JSON is very loose by design, which makes it hard for any converter to infer a good Protobuf schema from a single example:

- **Enums**: In JSON, `"status": "available"` looks like any other string, so the converter has no way to know it should be a Protobuf `enum`.
- **Numbers**: JSON only has one number type, whereas Protobuf has `int32`, `int64`, `uint32`, `sint32`, `float`, `double`, and more. Give the converter a `0` and it just has to guess.
- **Maps**: Everything in JSON is an object (`{ ... }`), so the tool can't tell whether a field should be a `map<string, string>` with arbitrary keys or a fixed `message`.
- **`oneof`**: A single JSON sample won't tell the converter that two fields are mutually exclusive.

## Getting it wrong

It gets worse when the input JSON has `null` values or fields that change types across records.

### Null fields

If a field is set to `null`, JSON-to-Proto falls back to `google.protobuf.Any`, which is almost never what you want:

```json
{
    "id": 1234,
    "name": null
}
```

yields:

```protobuf
syntax = "proto3";

import "google/protobuf/any.proto";

message SomeMessage {
    uint32 id = 1;
    google.protobuf.Any name = 2;
}
```

You definitely do not want `google.protobuf.Any` for a user's `name` field just because one sample record happened to be null.

### Multi-typed fields

Here is an array where `id` is a string on one object and an integer on another:

```json
{
    "users": [
        {"type":"admin", "id": "admin-1"},
        {"type":"user", "id": 1234}
    ]
}
```

The output is:

```protobuf
syntax = "proto3";

message SomeMessage {

    message Users {
        string type = 1;
        string id = 2;
    }

    repeated Users users = 1;
}
```

It picked `string` for `user.id` only because the first element had a string. Swap the order of the two items in the array:

```json
{
    "users": [
        {"type":"user", "id": 1234},
        {"type":"admin", "id": "admin-1"}
    ]
}
```

And now you get:

```protobuf
syntax = "proto3";

message SomeMessage {

    message Users {
        string type = 1;
        uint32 id = 2;
    }

    repeated Users users = 1;
}
```

That's flat-out wrong, since there is no way to put `"admin-1"` into a `uint32`. The same thing happens with mixed-type lists:

```json
{
    "items": [1, "2", 3.3, null]
}
```

gives you:

```protobuf
syntax = "proto3";

message SomeMessage {
    repeated uint32 items = 1;
}
```

For a genuinely mixed list like that, I would use [google.protobuf.Value](https://protobuf.dev/reference/protobuf/google.protobuf/#value). It handles nulls, numbers, strings, booleans, lists, and objects, and it maps straight to JSON. Even better: a field with multiple types is usually a sign of messy API design. A Protobuf migration is a good excuse to split it into properly typed fields.

## Should you use it?

If you use JSON-to-Proto, feed it complete JSON with no `null` fields and realistic numbers. Plan on editing almost everything it outputs. Check the integer types, turn string statuses into enums, add maps or `oneof` where needed, and remove any stray `google.protobuf.Any` imports.

For small or medium schemas, I'd just skip the converter and write the `.proto` file by hand. Protobuf syntax is easy enough to pick up from the [official docs](https://protobuf.dev/). You'll spend less time than you would fixing bad type guesses later.
