---
title: "The Hidden Cost of google.protobuf.Value"
date: "2026-06-16T10:00:00Z"
categories: ["article"]
tags: ["protobuf", "golang", "performance", "json", "software-architecture"]
description: "The hidden performance cost of dynamic Protobuf in Go."
cover: "cover.svg"
images: ["/posts/hidden-cost-of-google-protobuf-value/cover.svg"]
featuredalt: ""
featuredpath: "date"
slug: "hidden-cost-of-google-protobuf-value"
type: "posts"
devtoSkip: true
---

When teams move a legacy JSON API over to gRPC, they almost always run into the same awkward spot: a blob of unstructured JSON (usually named `metadata` or `extra_properties`, because of course it is) that nobody wants to type out into a real schema. So they reach for [`google.protobuf.Value`](https://protobuf.dev/reference/protobuf/google.protobuf/#value) or [`google.protobuf.Struct`](https://protobuf.dev/reference/protobuf/google.protobuf/#struct) and call it a day.

Both of these live in Protobuf's Well-Known Types, the bundle of standard Google-defined schemas (alongside `Timestamp`, `Duration`, and `Any`) that ship with the compiler so every language agrees on how to represent common stuff.

Sounds convenient. Before we see how fast (or... not fast) they run, let's look at what these types actually look like under the hood.

### The `Value` Message

The core building block here is [`google.protobuf.Value`](https://protobuf.dev/reference/protobuf/google.protobuf/#value). Its official definition is basically a `oneof` covering every valid JSON type:

```protobuf
message Value {
  oneof kind {
    NullValue null_value = 1;
    double number_value = 2;
    string string_value = 3;
    bool bool_value = 4;
    Struct struct_value = 5;
    ListValue list_value = 6;
  }
}
```

So a single `google.protobuf.Value` can hold null, a number (always stored as a 64-bit float, which will matter in a minute), a string, a boolean, a nested `Struct`, or a `ListValue` array.

You reach for `Value` when a field's type isn't fixed at compile time. Maybe it's a string today and a nested object tomorrow. In Go, that compiles down to a struct holding an unexported `oneof` interface, so you end up doing type assertions or calling helper getters just to figure out what's inside.

### The `Struct` Message

For a whole JSON object (arbitrary string keys mapped to arbitrary values), Protobuf gives you [`google.protobuf.Struct`](https://protobuf.dev/reference/protobuf/google.protobuf/#struct). Under the hood, it's just a map of strings to `Value`:

```protobuf
message Struct {
  map<string, Value> fields = 1;
}
```

In Go, `Struct` ends up feeling like a clunkier `map[string]any`. You can drop one directly onto a message as a top-level field (`google.protobuf.Struct metadata = 1;`), or nest them recursively because `Struct` is itself one of the branches inside `Value`. That recursion is what lets `Struct` and `Value` mimic arbitrary, deeply nested JSON trees with lists and primitives inside.

On paper, this looks like a nice escape hatch. You get to pass around free-form JSON-like blobs and skip writing a rigid schema up front. And since Protobuf is famous for being tiny and fast, it's pretty natural to assume dynamic Protobuf still beats plain old JSON.

I decided to test that assumption. Turns out I had it completely backwards.

Protobuf is fast because the compiler knows the exact shape of your data ahead of time. Throw away the schema and stuff everything into `google.protobuf.Value` or `google.protobuf.Struct`, and you throw away almost every trick that made Protobuf fast in the first place.

## The Structural Cost of Dynamic Data

Okay, let's see why `google.protobuf.Value` gets so bloated on the wire compared to compact JSON. Remember how `google.protobuf.Struct` is defined as `map<string, Value> fields = 1;`?

Maps in Protobuf aren't actually a real wire primitive. On the wire, a map is secretly just a repeated list of generated key-value sub-messages. That `fields` map encodes identically to this:

```protobuf
message MapEntry {
  string key = 1;
  google.protobuf.Value value = 2;
}

// Inside google.protobuf.Struct:
repeated MapEntry fields = 1;
```

Every single key-value pair becomes a nested `MapEntry` sub-message with two inner fields, and every layer brings its own tag and length bytes along for the ride.

On small payloads, all that framing can easily outweigh the actual data. Take one tiny key-value pair, `"age": 30`, and line up the bytes side by side.

### Wire Format Layout Comparison

#### 1. Compact JSON (10 bytes)

Here's the plain JSON version:

```json
{"age":30}
```

That's 10 bytes total: 2 for the braces, 5 for `"age"` with quotes, 1 for the colon, and 2 for `"30"`. Simple enough.

#### 2. Dynamic Protobuf (Protoscope Representation)

Now let's look at the exact same data encoded as a `google.protobuf.Struct`, written out in [Protoscope](https://github.com/protocolbuffers/protoscope) so we can actually read the raw wire format:

```protoscope
1: {           # Struct.fields map entry header        -> 2 Bytes
  1: "age"     # MapEntry.key (tag/len + "age" string) -> 5 Bytes
  2: {         # MapEntry.value Value wrapper header   -> 2 Bytes
    2: 30.0    # Value.number_value double field       -> 9 Bytes
  }
}
```

Each pair of `{}` braces is a length-delimited sub-message (a field tag plus a length byte), the `1:` and `2:` prefixes are field numbers, and `30.0` compiles to field tag 2 followed by a fixed 8-byte float. Add it all up (2 + 5 + 2 + 9) and you get 18 bytes. Almost double the JSON size for one field.

Right away, the double nesting burns 7 bytes purely on tags and length prefixes before you even get to the key or the number. That header overhead alone is almost as big as the entire JSON string.

You also lose field name compression. Half the reason static Protobuf stays small is that `"age"` disappears from the wire and turns into a 1-byte field tag. With no schema to look up, `google.protobuf.Struct` has to ship the literal string `"age"` every single time.

And then there are numbers. Every single one gets encoded as a 64-bit IEEE float. Static Protobuf would cram `30` into a single varint byte, and JSON only needs two ASCII characters. Dynamic Protobuf shoves it into 8 bytes no matter how small the integer is (huge numbers fare a little better here since JSON prints every digit as text, though small ints get wrecked). Look at `30` in all three formats:

```text
Compact JSON ("30"):
00110011 00110000 -> 2 bytes

Static Protobuf (Varint 30):
00011110 -> 1 byte

Dynamic Protobuf (30.0 double-precision float):
00000000 00000000 00000000 00000000 
00000000 00000000 00111110 01000000 -> 8 bytes (little-endian)
```

Put all that together and dynamic Protobuf regularly ends up bigger on the wire than compact JSON. Of course, your payload shape matters a lot here. Lots of keys, small integers, and nested objects get hit hardest. A payload that's mostly one giant 50 KB string won't notice a few extra framing bytes.

### Wire Inefficiency vs. Runtime Inefficiency

The wire bloat is actually only part of the annoyance. Dynamic Protobuf hits you in two separate places, and depending on what you're building, one might bother you way more than the other.

On the wire, repeated field names, nested map entries, and 8-byte floats inflate payload size. That shows up in bandwidth bills, database storage, and Kafka or event broker throughput. In memory, Go's `structpb` package builds a pointer-heavy, interface-boxed tree that makes the garbage collector and CPU work overtime. Even if you don't care about a few extra bytes over the network, a busy Go service deserializing these trees all day will feel it.

I wanted real numbers for both, so I put together a benchmark suite.

## The Benchmark Setup

I wrote a set of Go benchmarks comparing standard JSON against a handful of Protobuf setups across three payload sizes. All the code lives in the [sudorandom/kmcd.dev](https://github.com/sudorandom/kmcd.dev/tree/main/content/posts/2026/google-protobuf-value-considered-harmful/benchmarks) repo if you want to poke at it or run it yourself.

Here are the three test payloads:
* **Small:** A flat object with 4 fields (a string ID, a boolean, an integer age, and a float score).
* **Medium:** A nested user signup event with an actor sub-object, string tags, and a metadata map.
* **Large:** An array repeating that Medium event 100 times.

I kept this focused on Go's JSON packages vs. Protobuf and its Well-Known Types. I didn't drag in MessagePack, CBOR, BSON, Avro, or FlatBuffers (that's a whole other rabbit hole).

### Benchmark Variants

Here's everything in the lineup:

| Variant | Format | Description |
| :--- | :---: | :--- |
| **Concrete (JSON)** | JSON | Serializes a standard concrete Go struct using Go's standard [`encoding/json`](https://pkg.go.dev/encoding/json) library (JSON v1). |
| **Concrete (JSONv2)** | JSON | Serializes a standard concrete Go struct using the experimental, higher-performance [`github.com/go-json-experiment/json`](https://pkg.go.dev/github.com/go-json-experiment/json) library (JSON v2). |
| **Map (JSON)** | JSON | Serializes a generic, schema-less Go map (`map[string]any`) using the standard [`encoding/json`](https://pkg.go.dev/encoding/json) library. |
| **Map (JSONv2)** | JSON | Serializes a generic, schema-less Go map (`map[string]any`) using the experimental [`github.com/go-json-experiment/json`](https://pkg.go.dev/github.com/go-json-experiment/json) library. |
| **Concrete (proto)** | Protobuf | Serializes statically generated Protobuf messages using Go's official [`google.golang.org/protobuf/proto`](https://pkg.go.dev/google.golang.org/protobuf/proto) library. |
| **Concrete (vtproto)** | Protobuf | Serializes statically generated Protobuf messages using PlanetScale's optimized, reflection-free [`vtproto`](https://github.com/planetscale/vtprotobuf) generator. |
| **google.protobuf.Any (proto)** | Protobuf | Serializes static Protobuf messages wrapped in a dynamic, polymorphic Well-Known Type [`google.protobuf.Any`](https://protobuf.dev/reference/protobuf/google.protobuf/#any). |
| **google.protobuf.Value (proto)** | Protobuf | Serializes schema-less dynamic payloads using the Well-Known Type [`google.protobuf.Value`](https://protobuf.dev/reference/protobuf/google.protobuf/#value) ([`structpb`](https://pkg.go.dev/google.golang.org/protobuf/types/known/structpb)). |
| **Protobuf + JSON** | Protobuf | Bypasses the dynamic WKT wrapper by storing the raw serialized JSON string directly inside an opaque Protobuf string/bytes field (Opaque JSON Packaging). |
| **Concrete (JSONProto)** | JSON | Serializes statically generated Protobuf messages into JSON format using Go's official [`protojson`](https://pkg.go.dev/google.golang.org/protobuf/encoding/protojson) encoder. |
| **google.protobuf.Value (JSONProto)** | JSON | Serializes dynamic [`google.protobuf.Value`](https://protobuf.dev/reference/protobuf/google.protobuf/#value) payloads into JSON format using Go's official [`protojson`](https://pkg.go.dev/google.golang.org/protobuf/encoding/protojson) encoder. |
| **google.protobuf.Any (JSONProto)** | JSON | Serializes polymorphic [`google.protobuf.Any`](https://protobuf.dev/reference/protobuf/google.protobuf/#any) wrappers into JSON format using Go's official [`protojson`](https://pkg.go.dev/google.golang.org/protobuf/encoding/protojson) encoder. |

Quick aside on `Any` vs. `Value`: they don't solve the same problem. `Any` isn't schema-less at all; it's a schema-dispatch wrapper where a real schema exists and the receiver knows about it. `Value` assumes there is no schema. I still included `Any` here because teams constantly grab `Value` when what they actually needed was polymorphism.

Also, to keep the unmarshaling numbers fair, every benchmark fully decodes both the outer envelope and whatever sits inside it:
* **`google.protobuf.Any`** doesn't stop at raw bytes; it unpacks the inner message into a concrete Go struct via `anypb.UnmarshalTo()`.
* **`Protobuf + JSON`** parses the inner JSON string all the way into a concrete Go struct with `json.Unmarshal()`.
* **`google.protobuf.Value`** decodes the full tree of `structpb` objects.

In production, `Any` and `Protobuf + JSON` actually have a nice bonus that these benchmarks don't even credit them for: intermediate proxies or routers can forward or store the envelope and skip decoding the inner payload completely. Here, I forced full decoding so we're comparing the true end-to-end parsing cost.

For the dynamic Protobuf tests, the outer message uses the standard `structpb` setup:

```protobuf
syntax = "proto3";
package event;

import "google/protobuf/struct.proto";

message EventEnvelope {
  string id = 1;
  int64 timestamp = 2;
  google.protobuf.Value payload = 3; // Dynamic payload field
}
```

### Benchmark Disclaimer and Workload Caveats

Obligatory microbenchmark caveat: your mileage will vary. Hardware, Go version, GC tuning, and the exact shape of your payloads all shift the numbers around. Map-heavy payloads are extra brutal for `google.protobuf.Struct` because of Go's map overhead, and deeply nested objects rack up way more allocations than flat ones. Fancy pooling or struct reuse in a hot service can also change where the bottleneck lands. Always test with your own data before tearing up an architecture.

One more thing: these runtime numbers are specific to Go and the `structpb` package. Other languages allocate and parse differently, even though the wire-format bloat applies everywhere.

And to be clear, `google.protobuf.Value` isn't evil. For an admin panel, a low-volume config API, or an internal tool where flexibility beats raw throughput, it's totally fine. The pain only starts when you put it in the middle of a busy hot path.

---

## Benchmark Results

I ran everything on an Apple M1 Pro with Go 1.26.

### Wire Size

First up: raw byte size. Since Protobuf has a reputation for tiny payloads, it's easy to assume `google.protobuf.Value` will at least come out smaller than JSON. Let's check.

*Note: These are raw serialized sizes before any gzip or zstd transport compression. Compression shrinks repeated JSON keys a lot, though it helps repeated keys inside Protobuf map entries too.*

{{< tabs >}}
  {{< tab name="Small Payload" >}}
{{< chart >}}
{
  "type": "bar",
  "data": {
    "labels": [
      "Concrete (proto)",
      "google.protobuf.Value (proto)",
      "google.protobuf.Any (proto)",
      "Protobuf + JSON",
      "Concrete (JSON)",
      "Concrete (JSONProto)",
      "google.protobuf.Value (JSONProto)",
      "google.protobuf.Any (JSONProto)"
    ],
    "datasets": [
      {
        "label": "Small Payload (Bytes)",
        "data": [25, 74, 74, 57, 55, 55, 55, 111],
        "backgroundColor": [
          "rgba(0, 191, 255, 0.75)",
          "rgba(0, 191, 255, 0.75)",
          "rgba(0, 191, 255, 0.75)",
          "rgba(0, 191, 255, 0.75)",
          "rgba(255, 165, 0, 0.75)",
          "rgba(186, 85, 211, 0.75)",
          "rgba(186, 85, 211, 0.75)",
          "rgba(186, 85, 211, 0.75)"
        ],
        "borderColor": [
          "rgba(0, 191, 255, 1)",
          "rgba(0, 191, 255, 1)",
          "rgba(0, 191, 255, 1)",
          "rgba(0, 191, 255, 1)",
          "rgba(255, 165, 0, 1)",
          "rgba(186, 85, 211, 1)",
          "rgba(186, 85, 211, 1)",
          "rgba(186, 85, 211, 1)"
        ],
        "borderWidth": 1
      }
    ]
  },
  "options": {
    "indexAxis": "y",
    "plugins": {
      "title": {
        "display": true,
        "text": "Serialized Data Size (Small Payload): lower is better",
        "color": "#fff"
      },
      "legend": {
        "labels": { "color": "#fff" },
        "customLegend": [
          { "text": "proto", "color": "rgba(0, 191, 255, 0.75)" },
          { "text": "json", "color": "rgba(255, 165, 0, 0.75)" },
          { "text": "jsonproto", "color": "rgba(186, 85, 211, 0.75)" }
        ]
      }
    },
    "scales": {
      "x": {
        "type": "linear",
        "min": 0,
        "ticks": { "color": "#fff" }
      },
      "y": {
        "ticks": { "color": "#fff" }
      }
    }
  }
}
{{< /chart >}}

<details>
<summary><b>Show data table</b></summary>

| Format / Config (Small Payload) | Serialized Size | % of JSON (lower is better) |
| :--- | :---: | :---: |
| **Concrete (JSON)** | 55 B | 100.0% (Baseline) |
| **Concrete (proto)** / **Concrete (vtproto)** | 25 B | **45.5%** |
| **Protobuf + JSON** | 57 B | 103.6% |
| **google.protobuf.Any (proto)** | 74 B | 134.5% |
| **google.protobuf.Value (proto)** | 74 B | 134.5% |
| **Concrete (JSONProto)** | 55 B | 100.0% |
| **google.protobuf.Value (JSONProto)** | 55 B | 100.0% |
| **google.protobuf.Any (JSONProto)** | 111 B | 201.8% |

</details>
  {{< /tab >}}
  {{< tab name="Medium Payload" >}}
{{< chart >}}
{
  "type": "bar",
  "data": {
    "labels": [
      "Concrete (proto)",
      "google.protobuf.Value (proto)",
      "google.protobuf.Any (proto)",
      "Protobuf + JSON",
      "Concrete (JSON)",
      "Concrete (JSONProto)",
      "google.protobuf.Value (JSONProto)",
      "google.protobuf.Any (JSONProto)"
    ],
    "datasets": [
      {
        "label": "Medium Payload (Bytes)",
        "data": [162, 328, 212, 294, 291, 293, 291, 349],
        "backgroundColor": [
          "rgba(0, 191, 255, 0.75)",
          "rgba(0, 191, 255, 0.75)",
          "rgba(0, 191, 255, 0.75)",
          "rgba(0, 191, 255, 0.75)",
          "rgba(255, 165, 0, 0.75)",
          "rgba(186, 85, 211, 0.75)",
          "rgba(186, 85, 211, 0.75)",
          "rgba(186, 85, 211, 0.75)"
        ],
        "borderColor": [
          "rgba(0, 191, 255, 1)",
          "rgba(0, 191, 255, 1)",
          "rgba(0, 191, 255, 1)",
          "rgba(0, 191, 255, 1)",
          "rgba(255, 165, 0, 1)",
          "rgba(186, 85, 211, 1)",
          "rgba(186, 85, 211, 1)",
          "rgba(186, 85, 211, 1)"
        ],
        "borderWidth": 1
      }
    ]
  },
  "options": {
    "indexAxis": "y",
    "plugins": {
      "title": {
        "display": true,
        "text": "Serialized Data Size (Medium Payload): lower is better",
        "color": "#fff"
      },
      "legend": {
        "labels": { "color": "#fff" },
        "customLegend": [
          { "text": "proto", "color": "rgba(0, 191, 255, 0.75)" },
          { "text": "json", "color": "rgba(255, 165, 0, 0.75)" },
          { "text": "jsonproto", "color": "rgba(186, 85, 211, 0.75)" }
        ]
      }
    },
    "scales": {
      "x": {
        "type": "linear",
        "min": 0,
        "ticks": { "color": "#fff" }
      },
      "y": {
        "ticks": { "color": "#fff" }
      }
    }
  }
}
{{< /chart >}}

<details>
<summary><b>Show data table</b></summary>

| Format / Config (Medium Payload) | Serialized Size | % of JSON (lower is better) |
| :--- | :---: | :---: |
| **Concrete (JSON)** | 291 B | 100.0% (Baseline) |
| **Concrete (proto)** / **Concrete (vtproto)** | 162 B | **55.7%** |
| **google.protobuf.Any (proto)** | 212 B | **72.9%** |
| **Protobuf + JSON** | 294 B | 101.0% |
| **google.protobuf.Value (proto)** | 328 B | 112.7% |
| **Concrete (JSONProto)** | 293 B | 100.7% |
| **google.protobuf.Value (JSONProto)** | 291 B | 100.0% |
| **google.protobuf.Any (JSONProto)** | 349 B | 119.9% |

</details>
  {{< /tab >}}
  {{< tab name="Large Payload" >}}
{{< chart >}}
{
  "type": "bar",
  "data": {
    "labels": [
      "Concrete (proto)",
      "google.protobuf.Value (proto)",
      "google.protobuf.Any (proto)",
      "Protobuf + JSON",
      "Concrete (JSON)",
      "Concrete (JSONProto)",
      "google.protobuf.Value (JSONProto)",
      "google.protobuf.Any (JSONProto)"
    ],
    "datasets": [
      {
        "label": "Large Payload (Bytes)",
        "data": [16500, 33104, 21200, 29205, 29201, 29412, 29201, 34900],
        "backgroundColor": [
          "rgba(0, 191, 255, 0.75)",
          "rgba(0, 191, 255, 0.75)",
          "rgba(0, 191, 255, 0.75)",
          "rgba(0, 191, 255, 0.75)",
          "rgba(255, 165, 0, 0.75)",
          "rgba(186, 85, 211, 0.75)",
          "rgba(186, 85, 211, 0.75)",
          "rgba(186, 85, 211, 0.75)"
        ],
        "borderColor": [
          "rgba(0, 191, 255, 1)",
          "rgba(0, 191, 255, 1)",
          "rgba(0, 191, 255, 1)",
          "rgba(0, 191, 255, 1)",
          "rgba(255, 165, 0, 1)",
          "rgba(186, 85, 211, 1)",
          "rgba(186, 85, 211, 1)",
          "rgba(186, 85, 211, 1)"
        ],
        "borderWidth": 1
      }
    ]
  },
  "options": {
    "indexAxis": "y",
    "plugins": {
      "title": {
        "display": true,
        "text": "Serialized Data Size (Large Payload): lower is better",
        "color": "#fff"
      },
      "legend": {
        "labels": { "color": "#fff" },
        "customLegend": [
          { "text": "proto", "color": "rgba(0, 191, 255, 0.75)" },
          { "text": "json", "color": "rgba(255, 165, 0, 0.75)" },
          { "text": "jsonproto", "color": "rgba(186, 85, 211, 0.75)" }
        ]
      }
    },
    "scales": {
      "x": {
        "type": "linear",
        "min": 0,
        "ticks": { "color": "#fff" }
      },
      "y": {
        "ticks": { "color": "#fff" }
      }
    }
  }
}
{{< /chart >}}

<details>
<summary><b>Show data table</b></summary>

| Format / Config (Large Payload) | Serialized Size | % of JSON (lower is better) |
| :--- | :---: | :---: |
| **Concrete (JSON)** | 29,201 B | 100.0% (Baseline) |
| **Concrete (proto)** / **Concrete (vtproto)** | 16,500 B | **56.5%** |
| **google.protobuf.Any (proto)** | 21200 B | **72.6%** |
| **Protobuf + JSON** | 29,205 B | 100.0% |
| **google.protobuf.Value (proto)** | 33,104 B | 113.4% |
| **Concrete (JSONProto)** | 29,412 B | 100.7% |
| **google.protobuf.Value (JSONProto)** | 29,201 B | 100.0% |
| **google.protobuf.Any (JSONProto)** | 34,900 B | 119.5% |

</details>
  {{< /tab >}}
{{< /tabs >}}

### Processing Throughput

Wire size is bad enough. Wait until you see the CPU and memory numbers. Every `Value` tree is wrapped in layers of pointers and interfaces, which means way more CPU work and a pile of heap allocations. Static Protobuf flies through marshaling, and PlanetScale's `vtproto` (which skips reflection and generates straight-line encoder code ahead of time) is absurdly fast.

{{< tabs >}}
  {{< tab name="Small Payload" >}}
{{< chart >}}
{
  "type": "bar",
  "data": {
    "labels": [
      "Concrete (vtproto)",
      "Concrete (proto)",
      "Concrete (JSON)",
      "google.protobuf.Any (proto)",
      "Protobuf + JSON",
      "Concrete (JSONv2)",
      "Map (JSON)",
      "Concrete (JSONProto)",
      "Map (JSONv2)",
      "google.protobuf.Value (proto)",
      "google.protobuf.Value (JSONProto)"
    ],
    "datasets": [
      {
        "label": "Small Payload (ns/op)",
        "data": [31, 104, 210, 287, 365, 365, 706, 761, 950, 2163, 3017],
        "backgroundColor": [
          "rgba(0, 191, 255, 0.75)",
          "rgba(0, 191, 255, 0.75)",
          "rgba(255, 165, 0, 0.75)",
          "rgba(0, 191, 255, 0.75)",
          "rgba(0, 191, 255, 0.75)",
          "rgba(255, 165, 0, 0.75)",
          "rgba(255, 165, 0, 0.75)",
          "rgba(186, 85, 211, 0.75)",
          "rgba(255, 165, 0, 0.75)",
          "rgba(0, 191, 255, 0.75)",
          "rgba(186, 85, 211, 0.75)"
        ],
        "borderColor": [
          "rgba(0, 191, 255, 1)",
          "rgba(0, 191, 255, 1)",
          "rgba(255, 165, 0, 1)",
          "rgba(0, 191, 255, 1)",
          "rgba(0, 191, 255, 1)",
          "rgba(255, 165, 0, 1)",
          "rgba(255, 165, 0, 1)",
          "rgba(186, 85, 211, 1)",
          "rgba(255, 165, 0, 1)",
          "rgba(0, 191, 255, 1)",
          "rgba(186, 85, 211, 1)"
        ],
        "borderWidth": 1
      }
    ]
  },
  "options": {
    "indexAxis": "y",
    "plugins": {
      "title": {
        "display": true,
        "text": "Marshaling Performance (Small Payload): lower is better",
        "color": "#fff"
      },
      "legend": {
        "labels": { "color": "#fff" },
        "customLegend": [
          { "text": "proto", "color": "rgba(0, 191, 255, 0.75)" },
          { "text": "json", "color": "rgba(255, 165, 0, 0.75)" },
          { "text": "jsonproto", "color": "rgba(186, 85, 211, 0.75)" }
        ]
      }
    },
    "scales": {
      "x": {
        "type": "linear",
        "min": 0,
        "ticks": { "color": "#fff" }
      },
      "y": {
        "ticks": { "color": "#fff" }
      }
    }
  }
}
{{< /chart >}}

<details>
<summary><b>Show data table</b></summary>

| Benchmark (Small Payload) | ns/op | Memory (B/op) | Allocations/op |
| :--- | :---: | :---: | :---: |
| **Concrete (vtproto)** | **31 ns** | **32 B** | **1** |
| **google.protobuf.Any (proto)** | 97 ns | 80 B | 1 |
| **Concrete (proto)** | 104 ns | 32 B | 1 |
| **Concrete (JSON)** | 212 ns | 64 B | 1 |
| **Protobuf + JSON** | 361 ns | 256 B | 4 |
| **Concrete (JSONv2)** | 372 ns | 112 B | 2 |
| **Map (JSON)** | 707 ns | 352 B | 10 |
| **Concrete (JSONProto)** | 774 ns | 512 B | 12 |
| **Map (JSONv2)** | 949 ns | 151 B | 9 |
| **google.protobuf.Value (proto)** | 1,598 ns | 208 B | 9 |
| **google.protobuf.Value (JSONProto)** | 2,461 ns | 704 B | 23 |

</details>
  {{< /tab >}}
  {{< tab name="Medium Payload" >}}
{{< chart >}}
{
  "type": "bar",
  "data": {
    "labels": [
      "Concrete (vtproto)",
      "Concrete (proto)",
      "google.protobuf.Any (proto)",
      "Concrete (JSON)",
      "Protobuf + JSON",
      "Concrete (JSONv2)",
      "Map (JSONv2)",
      "Map (JSON)",
      "Concrete (JSONProto)",
      "google.protobuf.Value (proto)",
      "google.protobuf.Value (JSONProto)"
    ],
    "datasets": [
      {
        "label": "Medium Payload (ns/op)",
        "data": [129, 366, 597, 656, 855, 1002, 1852, 2273, 2739, 6854, 10177],
        "backgroundColor": [
          "rgba(0, 191, 255, 0.75)",
          "rgba(0, 191, 255, 0.75)",
          "rgba(0, 191, 255, 0.75)",
          "rgba(255, 165, 0, 0.75)",
          "rgba(0, 191, 255, 0.75)",
          "rgba(255, 165, 0, 0.75)",
          "rgba(255, 165, 0, 0.75)",
          "rgba(255, 165, 0, 0.75)",
          "rgba(186, 85, 211, 0.75)",
          "rgba(0, 191, 255, 0.75)",
          "rgba(186, 85, 211, 0.75)"
        ],
        "borderColor": [
          "rgba(0, 191, 255, 1)",
          "rgba(0, 191, 255, 1)",
          "rgba(0, 191, 255, 1)",
          "rgba(255, 165, 0, 1)",
          "rgba(0, 191, 255, 1)",
          "rgba(255, 165, 0, 1)",
          "rgba(255, 165, 0, 1)",
          "rgba(255, 165, 0, 1)",
          "rgba(186, 85, 211, 1)",
          "rgba(0, 191, 255, 1)",
          "rgba(186, 85, 211, 1)"
        ],
        "borderWidth": 1
      }
    ]
  },
  "options": {
    "indexAxis": "y",
    "plugins": {
      "title": {
        "display": true,
        "text": "Marshaling Performance (Medium Payload): lower is better",
        "color": "#fff"
      },
      "legend": {
        "labels": { "color": "#fff" },
        "customLegend": [
          { "text": "proto", "color": "rgba(0, 191, 255, 0.75)" },
          { "text": "json", "color": "rgba(255, 165, 0, 0.75)" },
          { "text": "jsonproto", "color": "rgba(186, 85, 211, 0.75)" }
        ]
      }
    },
    "scales": {
      "x": {
        "type": "linear",
        "min": 0,
        "ticks": { "color": "#fff" }
      },
      "y": {
        "ticks": { "color": "#fff" }
      }
    }
  }
}
{{< /chart >}}

<details>
<summary><b>Show data table</b></summary>

| Benchmark (Medium Payload) | ns/op | Memory (B/op) | Allocations/op |
| :--- | :---: | :---: | :---: |
| **Concrete (vtproto)** | **123 ns** | **176 B** | **1** |
| **google.protobuf.Any (proto)** | 127 ns | 224 B | 1 |
| **Concrete (proto)** | 356 ns | 176 B | 1 |
| **Concrete (JSON)** | 634 ns | 464 B | 2 |
| **Protobuf + JSON** | 844 ns | 1,024 B | 4 |
| **Concrete (JSONv2)** | 985 ns | 608 B | 3 |
| **Map (JSONv2)** | 1,835 ns | 456 B | 12 |
| **Map (JSON)** | 2,346 ns | 1,200 B | 28 |
| **Concrete (JSONProto)** | 2,797 ns | 1,722 B | 34 |
| **google.protobuf.Value (proto)** | 4,872 ns | 736 B | 25 |
| **google.protobuf.Value (JSONProto)** | 7,828 ns | 2,750 B | 70 |

</details>
  {{< /tab >}}
  {{< tab name="Large Payload" >}}
{{< chart >}}
{
  "type": "bar",
  "data": {
    "labels": [
      "Concrete (vtproto)",
      "Concrete (proto)",
      "Concrete (JSON)",
      "google.protobuf.Any (proto)",
      "Protobuf + JSON",
      "Concrete (JSONv2)",
      "Map (JSONv2)",
      "Map (JSON)",
      "Concrete (JSONProto)",
      "google.protobuf.Value (proto)",
      "google.protobuf.Value (JSONProto)"
    ],
    "datasets": [
      {
        "label": "Large Payload (ns/op)",
        "data": [9065, 31060, 50746, 59813, 61323, 76945, 107436, 236591, 279812, 680700, 988728],
        "backgroundColor": [
          "rgba(0, 191, 255, 0.75)",
          "rgba(0, 191, 255, 0.75)",
          "rgba(255, 165, 0, 0.75)",
          "rgba(0, 191, 255, 0.75)",
          "rgba(0, 191, 255, 0.75)",
          "rgba(255, 165, 0, 0.75)",
          "rgba(255, 165, 0, 0.75)",
          "rgba(255, 165, 0, 0.75)",
          "rgba(186, 85, 211, 0.75)",
          "rgba(0, 191, 255, 0.75)",
          "rgba(186, 85, 211, 0.75)"
        ],
        "borderColor": [
          "rgba(0, 191, 255, 1)",
          "rgba(0, 191, 255, 1)",
          "rgba(255, 165, 0, 1)",
          "rgba(0, 191, 255, 1)",
          "rgba(0, 191, 255, 1)",
          "rgba(255, 165, 0, 1)",
          "rgba(255, 165, 0, 1)",
          "rgba(255, 165, 0, 1)",
          "rgba(186, 85, 211, 1)",
          "rgba(0, 191, 255, 1)",
          "rgba(186, 85, 211, 1)"
        ],
        "borderWidth": 1
      }
    ]
  },
  "options": {
    "indexAxis": "y",
    "plugins": {
      "title": {
        "display": true,
        "text": "Marshaling Performance (Large Payload): lower is better",
        "color": "#fff"
      },
      "legend": {
        "labels": { "color": "#fff" },
        "customLegend": [
          { "text": "proto", "color": "rgba(0, 191, 255, 0.75)" },
          { "text": "json", "color": "rgba(255, 165, 0, 0.75)" },
          { "text": "jsonproto", "color": "rgba(186, 85, 211, 0.75)" }
        ]
      }
    },
    "scales": {
      "x": {
        "type": "linear",
        "min": 0,
        "ticks": { "color": "#fff" }
      },
      "y": {
        "ticks": { "color": "#fff" }
      }
    }
  }
}
{{< /chart >}}

<details>
<summary><b>Show data table</b></summary>

| Benchmark (Large Payload) | ns/op | Memory (B/op) | Allocations/op |
| :--- | :---: | :---: | :---: |
| **Concrete (vtproto)** | **8,818 ns** | **18,432 B** | **1** |
| **google.protobuf.Any (proto)** | 13,042 ns | 22,400 B | 100 |
| **Concrete (proto)** | 30,748 ns | 18,432 B | 1 |
| **Concrete (JSON)** | 50,543 ns | 32,823 B | 2 |
| **Protobuf + JSON** | 60,580 ns | 98,877 B | 4 |
| **Concrete (JSONv2)** | 76,952 ns | 32,837 B | 3 |
| **Map (JSONv2)** | 106,291 ns | 35,259 B | 303 |
| **Map (JSON)** | 226,032 ns | 120,907 B | 2,702 |
| **Concrete (JSONProto)** | 284,717 ns | 243,744 B | 2,728 |
| **google.protobuf.Value (proto)** | 486,336 ns | 79,360 B | 2,401 |
| **google.protobuf.Value (JSONProto)** | 811,368 ns | 320,172 B | 6,260 |

</details>
  {{< /tab >}}
{{< /tabs >}}

Nobody is shocked that `Value` loses to static Protobuf. Of course it does. What actually caught me off guard is how badly it loses to plain JSON.

On the medium payload, static Protobuf marshals around 13x faster than `google.protobuf.Value`, and standard `encoding/json` still beats `Value` by over 7x. Now look at unmarshaling:

{{< tabs >}}
  {{< tab name="Small Payload" >}}
{{< chart >}}
{
  "type": "bar",
  "data": {
    "labels": [
      "Concrete (vtproto)",
      "Concrete (proto)",
      "google.protobuf.Any (proto)",
      "Concrete (JSONv2)",
      "Concrete (JSON)",
      "Map (JSONv2)",
      "Protobuf + JSON",
      "Concrete (JSONProto)",
      "Map (JSON)",
      "google.protobuf.Value (proto)",
      "google.protobuf.Value (JSONProto)"
    ],
    "datasets": [
      {
        "label": "Small Payload (ns/op)",
        "data": [32, 141, 315, 430, 936, 964, 1130, 1161, 1345, 1715, 3220],
        "backgroundColor": [
          "rgba(0, 191, 255, 0.75)",
          "rgba(0, 191, 255, 0.75)",
          "rgba(0, 191, 255, 0.75)",
          "rgba(255, 165, 0, 0.75)",
          "rgba(255, 165, 0, 0.75)",
          "rgba(255, 165, 0, 0.75)",
          "rgba(0, 191, 255, 0.75)",
          "rgba(186, 85, 211, 0.75)",
          "rgba(255, 165, 0, 0.75)",
          "rgba(0, 191, 255, 0.75)",
          "rgba(186, 85, 211, 0.75)"
        ],
        "borderColor": [
          "rgba(0, 191, 255, 1)",
          "rgba(0, 191, 255, 1)",
          "rgba(0, 191, 255, 1)",
          "rgba(255, 165, 0, 1)",
          "rgba(255, 165, 0, 1)",
          "rgba(255, 165, 0, 1)",
          "rgba(0, 191, 255, 1)",
          "rgba(186, 85, 211, 1)",
          "rgba(255, 165, 0, 1)",
          "rgba(0, 191, 255, 1)",
          "rgba(186, 85, 211, 1)"
        ],
        "borderWidth": 1
      }
    ]
  },
  "options": {
    "indexAxis": "y",
    "plugins": {
      "title": {
        "display": true,
        "text": "Unmarshaling Performance (Small Payload): lower is better",
        "color": "#fff"
      },
      "legend": {
        "labels": { "color": "#fff" },
        "customLegend": [
          { "text": "proto", "color": "rgba(0, 191, 255, 0.75)" },
          { "text": "json", "color": "rgba(255, 165, 0, 0.75)" },
          { "text": "jsonproto", "color": "rgba(186, 85, 211, 0.75)" }
        ]
      }
    },
    "scales": {
      "x": {
        "type": "linear",
        "min": 0,
        "ticks": { "color": "#fff" }
      },
      "y": {
        "ticks": { "color": "#fff" }
      }
    }
  }
}
{{< /chart >}}

<details>
<summary><b>Show data table</b></summary>

| Benchmark (Small Payload) | ns/op | Memory (B/op) | Allocations/op |
| :--- | :---: | :---: | :---: |
| **Concrete (vtproto)** | **32 ns** | **16 B** | **1** |
| **Concrete (proto)** | 141 ns | 96 B | 2 |
| **google.protobuf.Any (proto)** | 315 ns | 256 B | 5 |
| **Concrete (JSONv2)** | 430 ns | 48 B | 1 |
| **Concrete (JSON)** | 936 ns | 280 B | 6 |
| **Map (JSONv2)** | 964 ns | 408 B | 8 |
| **Protobuf + JSON** | 1,130 ns | 472 B | 9 |
| **Concrete (JSONProto)** | 1,161 ns | 336 B | 14 |
| **Map (JSON)** | 1,345 ns | 648 B | 20 |
| **google.protobuf.Value (proto)** | 1,715 ns | 832 B | 26 |
| **google.protobuf.Value (JSONProto)** | 3,220 ns | 1,256 B | 43 |

</details>
  {{< /tab >}}
  {{< tab name="Medium Payload" >}}
{{< chart >}}
{
  "type": "bar",
  "data": {
    "labels": [
      "Concrete (vtproto)",
      "Concrete (proto)",
      "google.protobuf.Any (proto)",
      "Concrete (JSONv2)",
      "Map (JSONv2)",
      "Concrete (JSON)",
      "Protobuf + JSON",
      "Map (JSON)",
      "Concrete (JSONProto)",
      "google.protobuf.Value (proto)",
      "google.protobuf.Value (JSONProto)"
    ],
    "datasets": [
      {
        "label": "Medium Payload (ns/op)",
        "data": [383, 690, 906, 1410, 2595, 3659, 3970, 4177, 4659, 5686, 10819],
        "backgroundColor": [
          "rgba(0, 191, 255, 0.75)",
          "rgba(0, 191, 255, 0.75)",
          "rgba(0, 191, 255, 0.75)",
          "rgba(255, 165, 0, 0.75)",
          "rgba(255, 165, 0, 0.75)",
          "rgba(255, 165, 0, 0.75)",
          "rgba(0, 191, 255, 0.75)",
          "rgba(255, 165, 0, 0.75)",
          "rgba(186, 85, 211, 0.75)",
          "rgba(0, 191, 255, 0.75)",
          "rgba(186, 85, 211, 0.75)"
        ],
        "borderColor": [
          "rgba(0, 191, 255, 1)",
          "rgba(0, 191, 255, 1)",
          "rgba(0, 191, 255, 1)",
          "rgba(255, 165, 0, 1)",
          "rgba(255, 165, 0, 1)",
          "rgba(255, 165, 0, 1)",
          "rgba(0, 191, 255, 1)",
          "rgba(255, 165, 0, 1)",
          "rgba(186, 85, 211, 1)",
          "rgba(0, 191, 255, 1)",
          "rgba(186, 85, 211, 1)"
        ],
        "borderWidth": 1
      }
    ]
  },
  "options": {
    "indexAxis": "y",
    "plugins": {
      "title": {
        "display": true,
        "text": "Unmarshaling Performance (Medium Payload): lower is better",
        "color": "#fff"
      },
      "legend": {
        "labels": { "color": "#fff" },
        "customLegend": [
          { "text": "proto", "color": "rgba(0, 191, 255, 0.75)" },
          { "text": "json", "color": "rgba(255, 165, 0, 0.75)" },
          { "text": "jsonproto", "color": "rgba(186, 85, 211, 0.75)" }
        ]
      }
    },
    "scales": {
      "x": {
        "type": "linear",
        "min": 0,
        "ticks": { "color": "#fff" }
      },
      "y": {
        "ticks": { "color": "#fff" }
      }
    }
  }
}
{{< /chart >}}

<details>
<summary><b>Show data table</b></summary>

| Benchmark (Medium Payload) | ns/op | Memory (B/op) | Allocations/op |
| :--- | :---: | :---: | :---: |
| **Concrete (vtproto)** | **383 ns** | **432 B** | **14** |
| **Concrete (proto)** | 690 ns | 560 B | 15 |
| **google.protobuf.Any (proto)** | 906 ns | 864 B | 18 |
| **Concrete (JSONv2)** | 1,410 ns | 256 B | 4 |
| **Map (JSONv2)** | 2,595 ns | 1,392 B | 30 |
| **Concrete (JSON)** | 3,659 ns | 688 B | 19 |
| **Protobuf + JSON** | 3,970 ns | 1,392 B | 22 |
| **Map (JSON)** | 4,177 ns | 1,856 B | 54 |
| **Concrete (JSONProto)** | 4,659 ns | 1,304 B | 58 |
| **google.protobuf.Value (proto)** | 5,686 ns | 2,888 B | 90 |
| **google.protobuf.Value (JSONProto)** | 10,819 ns | 4,080 B | 145 |

</details>
  {{< /tab >}}
  {{< tab name="Large Payload" >}}
{{< chart >}}
{
  "type": "bar",
  "data": {
    "labels": [
      "Concrete (vtproto)",
      "Concrete (proto)",
      "google.protobuf.Any (proto)",
      "Concrete (JSONv2)",
      "Map (JSONv2)",
      "Map (JSON)",
      "Concrete (JSON)",
      "Protobuf + JSON",
      "Concrete (JSONProto)",
      "google.protobuf.Value (proto)",
      "google.protobuf.Value (JSONProto)"
    ],
    "datasets": [
      {
        "label": "Large Payload (ns/op)",
        "data": [43925, 67402, 90635, 137095, 219971, 337811, 345927, 358199, 473163, 585077, 1150365],
        "backgroundColor": [
          "rgba(0, 191, 255, 0.75)",
          "rgba(0, 191, 255, 0.75)",
          "rgba(0, 191, 255, 0.75)",
          "rgba(255, 165, 0, 0.75)",
          "rgba(255, 165, 0, 0.75)",
          "rgba(255, 165, 0, 0.75)",
          "rgba(255, 165, 0, 0.75)",
          "rgba(0, 191, 255, 0.75)",
          "rgba(186, 85, 211, 0.75)",
          "rgba(0, 191, 255, 0.75)",
          "rgba(186, 85, 211, 0.75)"
        ],
        "borderColor": [
          "rgba(0, 191, 255, 1)",
          "rgba(0, 191, 255, 1)",
          "rgba(0, 191, 255, 1)",
          "rgba(255, 165, 0, 1)",
          "rgba(255, 165, 0, 1)",
          "rgba(255, 165, 0, 1)",
          "rgba(255, 165, 0, 1)",
          "rgba(0, 191, 255, 1)",
          "rgba(186, 85, 211, 1)",
          "rgba(0, 191, 255, 1)",
          "rgba(186, 85, 211, 1)"
        ],
        "borderWidth": 1
      }
    ]
  },
  "options": {
    "indexAxis": "y",
    "plugins": {
      "title": {
        "display": true,
        "text": "Unmarshaling Performance (Large Payload): lower is better",
        "color": "#fff"
      },
      "legend": {
        "labels": { "color": "#fff" },
        "customLegend": [
          { "text": "proto", "color": "rgba(0, 191, 255, 0.75)" },
          { "text": "json", "color": "rgba(255, 165, 0, 0.75)" },
          { "text": "jsonproto", "color": "rgba(186, 85, 211, 0.75)" }
        ]
      }
    },
    "scales": {
      "x": {
        "type": "linear",
        "min": 0,
        "ticks": { "color": "#fff" }
      },
      "y": {
        "ticks": { "color": "#fff" }
      }
    }
  }
}
{{< /chart >}}

<details>
<summary><b>Show data table</b></summary>

| Benchmark (Large Payload) | ns/op | Memory (B/op) | Allocations/op |
| :--- | :---: | :---: | :---: |
| **Concrete (vtproto)** | **43,925 ns** | **58,168 B** | **1,508** |
| **Concrete (proto)** | 67,402 ns | 58,232 B | 1,509 |
| **google.protobuf.Any (proto)** | 90,635 ns | 86,400 B | 1,800 |
| **Concrete (JSONv2)** | 137,095 ns | 54,303 B | 309 |
| **Map (JSONv2)** | 219,971 ns | 144,699 B | 3,309 |
| **Map (JSON)** | 337,811 ns | 162,297 B | 4,313 |
| **Concrete (JSON)** | 345,927 ns | 70,584 B | 1,216 |
| **Protobuf + JSON** | 358,199 ns | 136,184 B | 1,219 |
| **Concrete (JSONProto)** | 473,163 ns | 119,256 B | 5,713 |
| **google.protobuf.Value (proto)** | 585,077 ns | 291,106 B | 9,011 |
| **google.protobuf.Value (JSONProto)** | 1,150,365 ns | 395,331 B | 14,414 |

</details>
  {{< /tab >}}
{{< /tabs >}}

On that medium payload, unmarshaling `google.protobuf.Value` takes around 5.7 microseconds and 90 allocations. Standard static Protobuf finishes in under 700 ns with 15 allocations. Even Go's plain `encoding/json` decoding straight into a `map[string]any` beats it.

### Appendix: The Hidden Cost of Construction

The benchmarks above only time raw marshal and unmarshal on messages that are already built. That's actually being pretty generous to `Value`.

In real Go code, you usually start with a `map[string]any` or regular structs, turn them into a `structpb.Value` via `NewValue` before sending, and then call `.AsInterface()` on the other side to get something usable back. Here's what just that translation tax costs:

| Payload | Phase | Time (ns/op) | Memory (B/op) | Allocations/op |
| :--- | :--- | :---: | :---: | :---: |
| **Small** | Construction (`NewValue`) | 504 ns | 671 B | 13 |
| | Conversion (`AsInterface`) | 300 ns | 368 B | 5 |
| **Medium** | Construction (`NewValue`) | 2,076 ns | 2,223 B | 43 |
| | Conversion (`AsInterface`) | 1,127 ns | 1,240 B | 19 |
| **Large** | Construction (`NewValue`) | 200,092 ns | 223,407 B | 4,305 |
| | Conversion (`AsInterface`) | 129,140 ns | 125,818 B | 1,902 |

That conversion round-trip adds another 3.2 microseconds and 62 heap allocations on a medium payload. Stack that on top of marshaling and unmarshaling and the whole lifecycle gets pretty ugly on a busy Go service.

## The Root Cause: Allocations and Pointer Chasing

So why does Go's runtime hate `structpb.Value` this much?

Start with allocations. Go is statically typed, so modeling an arbitrary JSON tree means nesting pointers and interfaces everywhere. Every map entry, list element, and leaf value gets its own `*structpb.Value` heap allocation, and every node is a separate Protobuf message (`Value`, `Struct`, or `ListValue`) that has to be walked recursively on the way in and out. On the large payload, that blows up to over 9,000 heap allocations per call. The garbage collector does not appreciate that. On top of the allocation storm, `structpb` boxes values behind interfaces, which ties the Go compiler's hands and blocks the optimizations it normally applies to concrete structs.

Memory layout makes it even worse. A generated static Protobuf message compiles to a flat Go struct sitting in a nice contiguous chunk of memory. A `structpb.Value` tree is a scattered graph of heap objects linked by pointers. Every traversal turns into nonstop pointer chasing, which wrecks cache locality, spikes L1/L2 cache misses, and leaves the CPU prefetcher guessing blind.

## Are You Actually Solving a Dynamic Data Problem?

Most of the `google.protobuf.Value` fields I've seen in the wild aren't actually dynamic. They're old JSON blobs somebody copy-pasted over during a gRPC migration and never went back to clean up. Worth pausing and asking: does this payload actually have a known, documented shape? If it's stable enough to write down in your API docs, it's stable enough to put in a `.proto` file.

## High-Performance Alternatives

None of this means Protobuf is slow. The slowdown comes specifically from bolting schema-less, JSON-style trees onto Protobuf via `Struct` and `Value`.

### Polymorphism: Use `google.protobuf.Any`

Sometimes your payload really can be one of several different message types, as long as they all come from known schemas. That's what `google.protobuf.Any` is for: it packs a `type_url` string right next to the raw compiled binary bytes.

On the medium payload, `Any` stays pretty compact (around 210 bytes) and marshals way faster than `Value`. The catch is that the receiver has to know every type it might unpack. Your consuming Go binary needs those generated message types compiled in and registered so `anypb.UnmarshalTo()` can find the matching `type_url` in the global registry, otherwise unmarshaling fails. So `Any` is really schema dispatch, not a drop-in for free-form JSON. It also ships the full `type_url` string (like `type.googleapis.com/package.Message`) on the wire, which adds a few dozen bytes depending on how wordy your package names are and explains why `Any` comes out a bit larger than static Protobuf in the charts.

## Recommendations

Here's a quick flowchart for picking the right option:

{{< d2 max-height="100%" >}}
direction: down

style: {
  fill: transparent
}

Start: "Data Design Decision" {
  shape: oval
}

Q_Schema: "Fixed schema?" {
  shape: diamond
}

Stable: "Statically typed\nProtobuf fields"

Q_Flat: "Flat key-value\nstrings?" {
  shape: diamond
}

Flat: "map<string, string>"

Q_Opaque: "Opaque to\nmiddle layer?" {
  shape: diamond
}

Any: "google.protobuf.Any"

Q_Perf: "Care about\nperformance?" {
  shape: diamond
}

JSON: "Embedded JSON\nstring/bytes"

Value: "google.protobuf.Value"

Start -> Q_Schema

Q_Schema -> Stable: "Yes"
Q_Schema -> Q_Flat: "No"

Q_Flat -> Flat: "Yes"
Q_Flat -> Q_Opaque: "No"

Q_Opaque -> Any: "Yes"
Q_Opaque -> Q_Perf: "No"

Q_Perf -> JSON: "Yes"
Q_Perf -> Value: "No"
{{< /d2 >}}

### Model your actual data in Protobuf

Real, statically typed `.proto` fields win every time. You get the smallest payloads, the fastest parsing, compile-time type safety, and an API contract people can actually read. Do the schema work whenever you can. It's worth it.

### Use a native `map<string, string>` for flat attributes

For flat key-value strings like HTTP headers or tags, a plain `map<string, string>` is way cleaner. In Go it maps straight to a native `map[string]string` with none of the `Value` wrapper junk.

### Use `google.protobuf.Any` for middle-layer opacity

When intermediate routers or proxies just need to pass a payload along, `google.protobuf.Any` lets them forward or store the message untouched. Downstream consumers with the compiled schemas can unpack it later.

### Pack raw JSON into strings (Opaque JSON Packaging)

What if the data is genuinely unstructured and sits on a latency-sensitive hot path? Honestly, the fastest move is to stuff the raw JSON string into a plain `string` or `bytes` field inside your Protobuf message.

Let's be honest: this feels gross. A raw, stringified JSON blob sitting inside a binary Protobuf envelope feels like a crime against schema design, wrecks your generated API docs, and is objectively a hack. Schema-first tooling like OpenAPI generators, Buf, or gRPC gateways can't see inside an opaque string, so downstream teams end up reading out-of-band docs instead of generated types. Definitely a last resort.

Still, on a hot path, the CPU doesn't care about architectural purity. A raw JSON field lets Go's JSON parser do the work directly, which saves a ton of allocations and cycles. Out of every truly schema-less option in these benchmarks, it came out on top. **You may not like it, but this might be what peak performance looks like**:

```protobuf
message EventEnvelope {
  string event_json = 1;
  int64 timestamp = 2;
}
```

### Use `google.protobuf.Value` for low-throughput dynamic data

Sometimes you just want a standard way to pass around arbitrary JSON in Protobuf and latency isn't an issue. In low-volume services, the built-in Well-Known Types are completely fine and save you from writing custom glue code.

## Conclusion

The whole reason Protobuf is fast is that the schema gets locked in at compile time. Reach for `google.protobuf.Value` and you hand all of that back, and in Go you eat the overhead in both payload size and allocations. If you have a real schema, write the `.proto`. If you genuinely don't and you care about throughput, a plain JSON string inside a Protobuf field feels ugly, sure, and it will still run circles around `Value`.
