---
categories: ["article"]
tags: ["typescript", "protobuf", "javascript"]
date: "2026-09-09T10:00:00Z"
title: "Comparing TypeScript Protobuf Libraries in 2026"
description: "Benchmarking Protobuf-ES, ts-proto, protobuf.js, and google-protobuf in the browser reveals sharp trade-offs between speed, bundle size, and spec compliance."
cover: "cover.svg"
images: ["/posts/protobuf-typescript/cover.svg"]
featuredalt: ""
featuredpath: "date"
linktitle: ""
slug: "protobuf-typescript"
type: "posts"
devtoSkip: true
canonical_url: https://kmcd.dev/posts/protobuf-typescript/
draft: true
---

I expected the newer TypeScript Protobuf libraries to perform similarly once bundled. Instead, the published releases split sharply across runtime speed, bundle-size scaling, and spec compliance. `protobuf.js` led on encoding at nearly a million operations per second, `ts-proto` led on decoding at over a million, and Protobuf-ES (v2.17.0) had zero conformance failures plus the slowest bundle growth as schemas expanded.

That encode gap bugged me, though. People often assume `protobuf.js` wins because of runtime `new Function` codegen, which breaks strict CSP policies. To test that, I built a small local prototype branch of Protobuf-ES (~380 net lines across 5 files in `@bufbuild/protobuf`, with zero `eval` tricks and zero changes to generated code). That branch hit ~939k encodes/s (2.8x faster than v2.17.0 and within 8% of static `protobuf.js`) and ~772k decodes/s (+36% over v2.17.0) in the same Chromium harness, passing every upstream conformance test while adding just 2.3 KiB minified (0.8 KiB gzipped) to the runtime.

Even if you stick strictly to what is published on npm today, Protobuf-ES is still the default I would pick for a new browser app. The other libraries still win in a few specific niches, though.

---

## Generated API Comparison

Before looking at benchmarks, it is worth comparing the code each generator expects you to write.

### Implementations at a Glance

| Library / Mode | API Style | Module Format | Oneof Representation | Runtime Descriptors |
| :--- | :--- | :--- | :--- | :--- |
| **Protobuf-ES** | Plain objects (`create`) + functions | Native ESM | Type-safe discriminated union (`case`/`value`) | Yes |
| **`ts-proto`** | Interfaces + static methods (`User.create`) | ESM / CommonJS | Flat optional fields (or discriminated union via option) | No |
| **`protobuf.js` (Static)** | Plain objects + static methods | ESM (via `--wrap`) / CommonJS | Property assignment + active case string property | No |
| **`google-protobuf`** | Getter / Setter class instances (`new User()`) | CommonJS only | Enums and individual getters (`hasNote()`, `getNote()`) | Limited / Legacy |

### Code Examples

#### Protobuf-ES (`@bufbuild/protobuf` v2.17.0)

```typescript
import { create, toBinary, fromBinary } from "@bufbuild/protobuf";
import { UserSchema } from "./gen/protobuf-es/user_pb.js";

// Message construction via helper
const user = create(UserSchema, {
  id: 42,
  name: "Alice",
  payload: { case: "note", value: "hello" }
});

const bytes = toBinary(UserSchema, user);
const decoded = fromBinary(UserSchema, bytes);

// Discriminated union narrowing
if (decoded.payload.case === "note") {
  console.log(decoded.payload.value.toUpperCase());
}
```

Protobuf-ES v2 dropped class wrappers in favor of plain JavaScript objects and standalone functions. The discriminated union representation is especially nice for `oneof` fields. The catch is that operations such as `create`, `toBinary`, and `fromBinary` also need the message descriptor (`UserSchema`).

#### `ts-proto` (v2.23.9)

```typescript
import { User } from "./gen/ts-proto/user.js";

// Message construction
const user = User.create({
  id: 42,
  name: "Alice",
  payload: { $case: "note", value: "hello" }
});

const bytes = User.encode(user).finish();
const decoded = User.decode(bytes);

if (decoded.payload?.$case === "note") {
  console.log(decoded.payload.value.toUpperCase());
}
```

By default, `ts-proto` emits separate optional properties for `oneof` fields, allowing several alternatives to be populated at once. The example above uses `oneof=unions-value`, which generates a proper discriminated union instead. This is a good API, but you have to know to enable it.

#### `protobuf.js` (Static Mode v8.8.1)

```typescript
import pkg from "./gen/protobufjs/benchmark.cjs";
const { User } = pkg.benchmark;

const user = User.create({
  id: 42,
  name: "Alice",
  note: "hello"
});

const bytes = User.encode(user).finish();
const decoded = User.decode(bytes);

// Virtual property holds the active field name
if (decoded.payload === "note") {
  console.log(decoded.note.toUpperCase());
}
```

Static `protobuf.js` generates JavaScript codecs alongside TypeScript declarations rather than native TypeScript source. Its message API is straightforward, but `oneof` fields are represented indirectly: the value lives in a normal property while a separate string property identifies which variant is active.

Static mode is what I use for the main comparison, though `protobuf.js` also has a reflection mode that parses `.proto` definitions at runtime. I kept reflection mode in the browser throughput charts because it compiles codecs on the fly with `new Function`.

#### `google-protobuf` (v4.0.3)

```typescript
import { User } from "./gen/google-protobuf/user_pb.cjs";

const user = new User();
user.setId(42);
user.setName("Alice");

const bytes = user.serializeBinary();
const decoded = User.deserializeBinary(bytes);
```

`google-protobuf` brings Java-style getters and setters to JavaScript. There is no native ESM output, `oneof` checks rely on numeric enums, and the whole API feels clunky next to modern TypeScript.

---

## Conformance and Spec Support

The upstream Protobuf conformance suite (v28.2) evaluates how strictly each library enforces binary and ProtoJSON specifications.

| Tested Library | Syntax / Edition | Binary Failures | ProtoJSON Failures | Total Required Failures |
| :--- | :---: | :---: | :---: | :---: |
| **Protobuf-ES** | Edition 2024 | 0 | 0 | **0** |
| **protobuf.js** (Static) | Edition 2024 | 6 | 38 | **44** |
| **google-protobuf** | Edition 2023 | 14 | 32 | **46** |
| **`ts-proto`** | proto3 | 515 | 849 | **1,364** |

Each implementation was tested against the newest syntax it claims to support, so the totals also reflect differences in edition support rather than only bugs in shared proto3 behavior.

### Where the Failures Come From

The largest divide is not binary encoding performance but access to schema metadata. Protobuf-ES retains descriptors at runtime, which gives it enough information to handle `Any`, ProtoJSON field-name mapping, validation annotations (via `@bufbuild/protovalidate`), and newer edition behavior. It passed every required test across both binary and ProtoJSON suites.

`ts-proto` deliberately removes that metadata. That produces lightweight TypeScript interfaces without an accompanying reflection model, but it also makes some specification behavior impossible to implement generically at runtime. Its high failure count (515 binary, 849 ProtoJSON) is therefore less a collection of isolated bugs than a consequence of the library’s architecture.

`protobuf.js` and `google-protobuf` land between those extremes. Both handle the core binary format well (recording 44 and 46 total failures respectively), but their failures cluster around newer editions and ProtoJSON edge cases.

---

## Bundle-Size Scaling Behavior

Both benchmark sections use the same schema across all four toolchains. Every implementation emits the exact same 294-byte wire payload, and decode timings cover full JavaScript object creation, not lazy getters.

The bundle-size results mostly come down to whether serialization logic lives in a shared runtime or is generated separately for every message type.

{{< tabs >}}
  {{< tab name="Minified Size" >}}
{{< chart >}}
{
  "type": "line",
  "data": {
    "labels": ["1", "5", "10", "20", "50", "100", "500", "1000"],
    "datasets": [
      {
        "label": "Protobuf-ES (Minified KiB)",
        "data": [58.14, 58.84, 59.71, 61.48, 66.79, 75.63, 147.24, 236.76],
        "borderColor": "rgba(0, 191, 255, 1)",
        "backgroundColor": "rgba(0, 191, 255, 0.05)",
        "tension": 0.1,
        "fill": false
      },
      {
        "label": "Protobuf-ES Prototype (Minified KiB)",
        "data": [60.47, 61.17, 62.04, 63.81, 69.11, 77.95, 149.56, 239.08],
        "borderColor": "rgba(0, 230, 160, 1)",
        "backgroundColor": "rgba(0, 230, 160, 0.05)",
        "borderDash": [5, 5],
        "tension": 0.1,
        "fill": false
      },
      {
        "label": "ts-proto (Minified KiB)",
        "data": [14.13, 21.49, 30.70, 49.13, 104.41, 196.55, 933.66, 1855.05],
        "borderColor": "rgba(255, 165, 0, 1)",
        "backgroundColor": "rgba(255, 165, 0, 0.05)",
        "tension": 0.1,
        "fill": false
      },
      {
        "label": "protobuf.js (Minified KiB)",
        "data": [51.25, 71.96, 97.84, 149.66, 305.11, 564.20, 2640.76, 5236.48],
        "borderColor": "rgba(135, 206, 250, 1)",
        "backgroundColor": "rgba(135, 206, 250, 0.05)",
        "tension": 0.1,
        "fill": false
      },
      {
        "label": "google-protobuf (Minified KiB)",
        "data": [243.67, 259.31, 278.88, 318.30, 436.54, 633.64, 2223.49, 4210.82],
        "borderColor": "rgba(186, 85, 211, 1)",
        "backgroundColor": "rgba(186, 85, 211, 0.05)",
        "tension": 0.1,
        "fill": false
      }
    ]
  },
  "options": {
    "plugins": {
      "title": {
        "display": true,
        "text": "Bundle Size Scaling Behavior (Minified Size): lower is better",
        "color": "#fff"
      }
    },
    "scales": {
      "x": {
        "ticks": { "color": "#fff" },
        "title": { "display": true, "text": "Number of Message Types", "color": "#fff" }
      },
      "y": {
        "type": "logarithmic",
        "min": 10,
        "ticks": { "color": "#fff" },
        "title": { "display": true, "text": "Bundle Size (KiB, Log Scale)", "color": "#fff" }
      }
    }
  }
}
{{< /chart >}}
  {{< /tab >}}
  {{< tab name="Gzipped Size" >}}
{{< chart >}}
{
  "type": "line",
  "data": {
    "labels": ["1", "5", "10", "20", "50", "100", "500", "1000"],
    "datasets": [
      {
        "label": "Protobuf-ES (Gzip KiB)",
        "data": [15.74, 16.00, 16.08, 16.20, 16.54, 17.11, 21.34, 25.26],
        "borderColor": "rgba(0, 191, 255, 1)",
        "backgroundColor": "rgba(0, 191, 255, 0.05)",
        "tension": 0.1,
        "fill": false
      },
      {
        "label": "Protobuf-ES Prototype (Gzip KiB)",
        "data": [16.48, 16.75, 16.82, 16.93, 17.26, 17.80, 21.94, 26.06],
        "borderColor": "rgba(0, 230, 160, 1)",
        "backgroundColor": "rgba(0, 230, 160, 0.05)",
        "borderDash": [5, 5],
        "tension": 0.1,
        "fill": false
      },
      {
        "label": "ts-proto (Gzip KiB)",
        "data": [4.59, 4.75, 4.93, 5.28, 6.20, 7.62, 18.02, 30.20],
        "borderColor": "rgba(255, 165, 0, 1)",
        "backgroundColor": "rgba(255, 165, 0, 0.05)",
        "tension": 0.1,
        "fill": false
      },
      {
        "label": "protobuf.js (Gzip KiB)",
        "data": [13.89, 14.24, 14.66, 15.43, 17.62, 20.95, 43.90, 71.87],
        "borderColor": "rgba(135, 206, 250, 1)",
        "backgroundColor": "rgba(135, 206, 250, 0.05)",
        "tension": 0.1,
        "fill": false
      },
      {
        "label": "google-protobuf (Gzip KiB)",
        "data": [41.81, 42.39, 43.15, 44.54, 48.50, 54.31, 98.60, 153.13],
        "borderColor": "rgba(186, 85, 211, 1)",
        "backgroundColor": "rgba(186, 85, 211, 0.05)",
        "tension": 0.1,
        "fill": false
      }
    ]
  },
  "options": {
    "plugins": {
      "title": {
        "display": true,
        "text": "Bundle Size Scaling Behavior (Gzipped Size): lower is better",
        "color": "#fff"
      },
      "legend": {
        "display": false
      }
    },
    "scales": {
      "x": {
        "ticks": { "color": "#fff" },
        "title": { "display": true, "text": "Number of Message Types", "color": "#fff" }
      },
      "y": {
        "type": "logarithmic",
        "min": 1,
        "ticks": { "color": "#fff" },
        "title": { "display": true, "text": "Bundle Size (KiB, Log Scale)", "color": "#fff" }
      }
    }
  }
}
{{< /chart >}}
  {{< /tab >}}
{{< /tabs >}}

<details>
<summary><b>Show complete scaling data table</b></summary>

| Message Types | Protobuf-ES (Min / Gzip) | Protobuf-ES Prototype (Min / Gzip) | `ts-proto` (Min / Gzip) | `protobuf.js` (Min / Gzip) | `google-protobuf` (Min / Gzip) |
| :--- | :---: | :---: | :---: | :---: | :---: |
| **1** | 58.14 KiB / 15.74 KiB | 60.47 KiB / 16.48 KiB | **14.13 KiB / 4.59 KiB** | 51.25 KiB / 13.89 KiB | 243.67 KiB / 41.81 KiB |
| **5** | 58.84 KiB / 16.00 KiB | 61.17 KiB / 16.75 KiB | **21.49 KiB / 4.75 KiB** | 71.96 KiB / 14.24 KiB | 259.31 KiB / 42.39 KiB |
| **10** | 59.71 KiB / 16.08 KiB | 62.04 KiB / 16.82 KiB | **30.70 KiB / 4.93 KiB** | 97.84 KiB / 14.66 KiB | 278.88 KiB / 43.15 KiB |
| **20** | 61.48 KiB / 16.20 KiB | 63.81 KiB / 16.93 KiB | **49.13 KiB / 5.28 KiB** | 149.66 KiB / 15.43 KiB | 318.30 KiB / 44.54 KiB |
| **50** | **66.79 KiB** / 16.54 KiB | 69.11 KiB / 17.26 KiB | 104.41 KiB / **6.20 KiB** | 305.11 KiB / 17.62 KiB | 436.54 KiB / 48.50 KiB |
| **100** | **75.63 KiB** / 17.11 KiB | 77.95 KiB / 17.80 KiB | 196.55 KiB / **7.62 KiB** | 564.20 KiB / 20.95 KiB | 633.64 KiB / 54.31 KiB |
| **500** | **147.24 KiB** / 21.34 KiB | 149.56 KiB / 21.94 KiB | 933.66 KiB / **18.02 KiB** | 2,640.76 KiB / 43.90 KiB | 2,223.49 KiB / 98.60 KiB |
| **1000** | **236.76 KiB / 25.26 KiB** | 239.08 KiB / 26.06 KiB | 1,855.05 KiB / 30.20 KiB | 5,236.48 KiB / 71.87 KiB | 4,210.82 KiB / 153.13 KiB |

</details>

Protobuf-ES starts with a ~58 KiB minified runtime, but adding message types is cheap since the generated files are mostly descriptors. Each extra type adds about 0.18 KiB.

The other three libraries put substantially more codec logic into every generated message.

`ts-proto` starts at just 14.13 KiB, which makes it the easy winner for small schemas. That lead disappears fast: each message adds roughly 1.84 KiB of generated code, so it crosses Protobuf-ES at around 27 message types and lands at 1.81 MiB by 1,000.

`protobuf.js` and `google-protobuf` scale even harder, hitting 5.11 MiB and 4.11 MiB minified at 1,000 types.

Gzip makes `ts-proto` look much closer to Protobuf-ES on paper (~30 KiB vs ~25 KiB at 1,000 messages) because repetitive generated codecs compress well over the wire. Network transfer is only part of the story, though. The browser still has to parse, compile, and evaluate the full 1.81 MiB of JavaScript on the main thread.

The dashed green line shows the Protobuf-ES runtime prototype. Because all of the optimizations stay inside `@bufbuild/protobuf` with zero per-message codegen, it pays a flat one-time cost of just 2.3 KiB minified (0.8 KiB gzipped) and keeps the exact same 0.18 KiB per-message slope. At 1,000 types it lands at 239.08 KiB minified, virtually indistinguishable from published v2.17.0 and still more than 7x smaller than `ts-proto` and 21x smaller than `protobuf.js`.

---

## Browser Runtime Performance

Bundle size is only half of the comparison. The implementations also take very different approaches to encoding and decoding at runtime.

{{< tabs >}}
  {{< tab name="Encode Throughput" >}}
{{< chart >}}
{
  "type": "bar",
  "data": {
    "labels": [
      "Protobuf-ES (v2.17.0)",
      "Protobuf-ES (Prototype)",
      "ts-proto",
      "protobuf.js",
      "protobuf.js (Reflection)",
      "google-protobuf"
    ],
    "datasets": [
      {
        "label": "Encode Throughput (ops/s)",
        "data": [
          332779,
          938967,
          344531,
          1025641,
          963855,
          54832
        ],
        "backgroundColor": [
          "rgba(0, 191, 255, 0.75)",
          "rgba(0, 230, 160, 0.85)",
          "rgba(255, 165, 0, 0.75)",
          "rgba(135, 206, 250, 0.75)",
          "rgba(30, 144, 255, 0.75)",
          "rgba(186, 85, 211, 0.75)"
        ],
        "borderColor": [
          "rgba(0, 191, 255, 1)",
          "rgba(0, 230, 160, 1)",
          "rgba(255, 165, 0, 1)",
          "rgba(135, 206, 250, 1)",
          "rgba(30, 144, 255, 1)",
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
        "text": "Encode Throughput (ops/s): higher is better",
        "color": "#fff"
      },
      "legend": {
        "display": false
      }
    },
    "scales": {
      "x": {
        "type": "linear",
        "min": 0,
        "ticks": {
          "color": "#fff"
        }
      },
      "y": {
        "ticks": {
          "color": "#fff"
        }
      }
    }
  }
}
{{< /chart >}}
  {{< /tab >}}
  {{< tab name="Decode Throughput" >}}
{{< chart >}}
{
  "type": "bar",
  "data": {
    "labels": [
      "Protobuf-ES (v2.17.0)",
      "Protobuf-ES (Prototype)",
      "ts-proto",
      "protobuf.js",
      "protobuf.js (Reflection)",
      "google-protobuf"
    ],
    "datasets": [
      {
        "label": "Decode Throughput (ops/s)",
        "data": [
          568182,
          772201,
          1117318,
          923788,
          919540,
          302572
        ],
        "backgroundColor": [
          "rgba(0, 191, 255, 0.75)",
          "rgba(0, 230, 160, 0.85)",
          "rgba(255, 165, 0, 0.75)",
          "rgba(135, 206, 250, 0.75)",
          "rgba(30, 144, 255, 0.75)",
          "rgba(186, 85, 211, 0.75)"
        ],
        "borderColor": [
          "rgba(0, 191, 255, 1)",
          "rgba(0, 230, 160, 1)",
          "rgba(255, 165, 0, 1)",
          "rgba(135, 206, 250, 1)",
          "rgba(30, 144, 255, 1)",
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
        "text": "Decode Throughput (ops/s): higher is better",
        "color": "#fff"
      },
      "legend": {
        "display": false
      }
    },
    "scales": {
      "x": {
        "type": "linear",
        "min": 0,
        "ticks": {
          "color": "#fff"
        }
      },
      "y": {
        "ticks": {
          "color": "#fff"
        }
      }
    }
  }
}
{{< /chart >}}
  {{< /tab >}}
{{< /tabs >}}

<details>
<summary><b>Show complete performance data table</b></summary>

| Implementation | Encode Throughput Median (Min - Max ops/s) | Decode Throughput Median (Min - Max ops/s) | Wire Size |
| :--- | :---: | :---: | :---: |
| **Protobuf-ES** (v2.17.0) | 332,779 (267,023 - 399,202) | 568,182 (497,512 - 581,395) | 294 B |
| **Protobuf-ES** (Prototype) | 938,967 (865,801 - 1,030,928) | 772,201 (743,494 - 800,000) | 294 B |
| **ts-proto** | 344,531 (280,112 - 428,266) | **1,117,318** (511,509 - 1,123,595) | 294 B |
| **protobuf.js** (Static) | **1,025,641** (952,381 - 1,052,632) | 923,788 (909,091 - 934,579) | 294 B |
| **protobuf.js** (Reflection) | 963,855 (917,431 - 1,020,408) | 919,540 (873,362 - 943,396) | 294 B |
| **google-protobuf** | 54,832 (48,757 - 61,671) | 302,572 (200,803 - 307,220) | 294 B |

</details>

In a typical request-driven web app, protobuf serialization is rarely the bottleneck. Even `google-protobuf`, the slowest encoder here, still clears 54,000 messages per second on a single thread. Published Protobuf-ES v2.17.0 and `ts-proto` sit around 333,000 to 345,000 encodes per second, which is far more throughput than most browser UIs ever need.

When serialization really is on the hot path, the published releases spread out fast.

Among published libraries, `protobuf.js` dominates encoding at roughly 964k to 1.03M ops/s, roughly 3x faster than Protobuf-ES v2.17.0 and `ts-proto`. Reflection mode builds specialized codecs at runtime with `new Function`, while static mode emits that code ahead of time and avoids CSP `unsafe-eval`.

On decoding, `ts-proto` leads the pack at 1.12 million ops/s, beating both `protobuf.js` modes (~920k to 924k ops/s) by writing fields straight into plain objects. Both `ts-proto` and Protobuf-ES v2.17.0 share `@bufbuild/protobuf/wire`, which is why their encode throughput is nearly identical. Protobuf-ES compiles per-field reader closures on first use, so it is much faster than older releases (~568k ops/s), though per-field `Map` lookup and closure dispatch still trail `ts-proto`'s inline `switch`.

`google-protobuf` finishes last on both encode (~55k ops/s) and decode (~303k ops/s). One caveat on decode: its default parser is lazy and leaves fields unread until you call getters, so the benchmark calls `.toObject()` to match the fully populated objects the other libraries return.

### How Close Can Protobuf-ES Get Under Strict CSP?

Right alongside `protobuf.js` on encoding, and a third faster on decoding, with a small runtime patch. The prototype bar above comes from a local branch of `@bufbuild/protobuf` (~380 net lines across 5 files) with zero `eval`, zero `new Function` tricks, and zero changes to generated code. It keeps strict UTF-8 validation, `bigint` 64-bit support, integer range checks, and unknown-field retention intact, passing all 5,649 upstream binary and JSON conformance checks (plus all 909 text-format checks) with zero failures.

The speedup comes from five small runtime changes:

* Synchronous `toBinary` and `fromBinary` calls reuse a single pooled `BinaryWriter` and `BinaryReader` (capped at 256 KiB retained buffer, with re-entrant fallback), plus a shared default read context.
* Each proto3 message builds its zero-value template via `JSON.parse` for a fast in-object V8 hidden class, and `@bufbuild/protobuf` compiles with `target: "es2018"` so `{ ...template }` stays native object spread (`CloneObjectIC`) and does not downlevel to `Object.assign`.
* `BinaryReader.readTag()` returns raw numeric tags to avoid allocating a `[fieldNo, wireType]` tuple per wire field, `BinaryReader.uint32()` unrolls 1-to-2-byte varints, fields under number 128 dispatch through a dense array, and `DataView` plus `$unknown` allocate lazily.
* `toBinary` precomputes wire tags at compile time, iterates maps with `for..in` to skip `Object.keys` array allocation, and checks 32-bit integers with Smi bit-checks (`(v | 0) === v`, `v >>> 0 === v`) before calling the slow validation helpers.
* `BinaryWriter.string()` raises its ASCII fast path from 32 to 127 bytes while `BinaryReader.string()` stays capped at 32 bytes so longer strings stay on native `TextDecoder`.

Those changes took Protobuf-ES from ~333k to ~939k encodes/s (2.8x faster, within 3% of reflection `protobuf.js` and 8% of static `protobuf.js`) and from ~568k to ~772k decodes/s (+36%), for a flat 2.3 KiB minified (0.8 KiB gzipped) runtime addition.

All of this stays inside the shared runtime and keeps Buf's existing descriptor-driven architecture intact. You skip the ~2 KiB per-message bundle tax of ahead-of-time codegen while closing nearly the entire encode gap to `protobuf.js`.

---

## Benchmark Setup and Reproducibility

I generated the same schema across all four toolchains, bundled each output with esbuild, and ran the resulting code in Chromium.

<details>
<summary><b>Show hardware, environment, and verification details</b></summary>

* **Hardware & OS:** Apple M1 Pro (8-core CPU, 16 GB RAM), macOS 26.6.2.
* **Execution Environments:** Node.js 26.13.1 and headless Chromium 159.0.8154.6 (Playwright 1.65.1).
* **Library Versions:**
  * **Protobuf-ES** (`@bufbuild/protobuf`): `2.17.0`
  * **`ts-proto`**: `2.23.9`
  * **`protobuf.js`**: `8.8.1` (compiled in static-module mode)
  * **`google-protobuf`**: `4.0.3`
* **Bundling & Optimization:** `esbuild 0.28.2` targeting `chrome120` in production mode.
* **Benchmark Harness:** Warmup of 5,000 iterations followed by 20 samples of 20,000 operations per sample. The encode benchmark measures total materialization (`toBinary()` or `.finish()`), while the decode benchmark measures complete JS object instantiation.
* **Correctness Verification:**
  1. Serialized payload verified at exactly 294 bytes across all generators.
  2. Cross-decoding verified across all contender outputs.
  3. Field content equality checked across nested structs, maps, oneofs, and repeated fields.

</details>

Benchmark adapter definitions are located in [`ts/adapters/`](https://github.com/sudorandom/kmcd.dev/tree/main/content/posts/2026/protobuf-typescript/ts/adapters/), and the runner script is available at [`ts/scripts/benchmark.ts`](https://github.com/sudorandom/kmcd.dev/blob/main/content/posts/2026/protobuf-typescript/ts/scripts/benchmark.ts).

---

## Final Recommendations

After running these tests, Protobuf-ES is still the library I would pick for a new browser application. Published v2.17.0 is already fast enough for almost every web app (~333k encodes/s, ~568k decodes/s), has the best API and conformance story, and keeps bundle size tiny as schemas grow. The small runtime prototype also shows that nearly all of the encode gap to `protobuf.js` is fixable inside `@bufbuild/protobuf` for ~2.3 KiB minified, with flat bundle scaling and zero `unsafe-eval`.

There are two meaningful exceptions today. For a small, self-contained schema or a decode-heavy stream, `ts-proto` saves initial bundle weight and leads published libraries on decode throughput. For encode-heavy browser pipelines or high-frequency WebSocket traffic where serialization sits directly on the critical path, static `protobuf.js` still holds a clear ~3x encode advantage over published Protobuf-ES.

I would not start a new TypeScript application with `google-protobuf`. Its CommonJS output, getter/setter API, and slow encoding make it hard to justify unless an existing codebase forces your hand.
