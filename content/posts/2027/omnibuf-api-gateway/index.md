---
title: "Making API Gateways Ridiculously Fast with OmniBuf"
date: "2027-01-12T10:00:00Z"
categories: ["article", "engineering"]
tags: ["omnibuf", "protobuf", "golang", "performance", "api-gateway", "serialization"]
keywords: ["omnibuf", "api gateway", "protobuf", "protowire", "jwt middleware", "binary wire splicing", "golang benchmarks"]
description: "How fast can an API gateway modify one field in a request body? I built a proxy in Go to compare Protobuf, protowire, and OmniBuf, getting the pooled rewrite down to 495 ns with zero allocations."
cover: "cover.svg"
images: ["/posts/omnibuf-api-gateway/cover.svg"]
linktitle: ""
slug: "omnibuf-api-gateway"
type: "posts"
devtoSkip: true
canonical_url: https://kmcd.dev/posts/omnibuf-api-gateway/
draft: true
---

An API gateway shouldn't have to deserialize an entire request to change a single field. To see how much that matters in Go, I built an auth proxy that verifies a JWT from the `Authorization` header, drops the header, and writes a `UserMetadata` field into the request body before forwarding it.

For a 400-item order, doing that with standard Protobuf decode and re-encode takes **144,842 ns and 3,136 allocations**. With [OmniBuf](/posts/omnibuf/), splicing the same payload takes **495 ns and 0 allocations**. All of the code, tests, and benchmarks are in [go/](https://github.com/sudorandom/kmcd.dev/tree/main/content/posts/2027/omnibuf-api-gateway/go).

## The test proxy

I used Go's `httputil.ReverseProxy` ([middleware.go](https://github.com/sudorandom/kmcd.dev/blob/main/content/posts/2027/omnibuf-api-gateway/go/internal/gateway/middleware.go)) in front of a small `net/http` server ([server.go](https://github.com/sudorandom/kmcd.dev/blob/main/content/posts/2027/omnibuf-api-gateway/go/internal/backend/server.go)) with two endpoints: `POST /v1/orders` and `POST /v1/events`. Both the Protobuf and OmniBuf versions are generated from the same `.proto` file ([gateway.proto](https://github.com/sudorandom/kmcd.dev/blob/main/content/posts/2027/omnibuf-api-gateway/go/proto/gateway/v1/gateway.proto)), where every request reserves field `#15` for `UserMetadata`:

```protobuf
message UserMetadata {
  string user_id = 1;
  string tenant_id = 2;
  string email = 3;
  repeated string roles = 4;
  int64 authenticated_at_unix = 5;
  string token_id = 6;
}

message CreateOrderRequest {
  string order_id = 1;
  // ... customer_email, currency, notes, tags, fee_breakdown_cents map, items ...
  UserMetadata user_meta = 15;
}
```

I'd normally put authenticated user info in HTTP headers. Once trusted auth data and untrusted client input share a body, you introduce a security problem we'll have to handle below.

Still, there are practical reasons to put `UserMetadata` in the request itself. How would you represent a list of user roles in an HTTP header? In `.proto`, it's a `repeated string`. If a backend later writes the request bytes to Kafka or an audit log, the caller identity stays attached too.

## Why you can't just append bytes

Both Protobuf and OmniBuf allow raw message concatenation. In theory, you could serialize `UserMetadata` as field `#15` and append it to the request bytes, never reading the original payload at all.

Unfortunately, the client can also populate field `#15`. On the wire, repeated occurrences of the same sub-message field **merge**, and any repeated fields inside them **concatenate**. If a caller sends a forged field `#15` containing `roles: ["superadmin"]` and the gateway appends the verified JWT claims with `roles: ["orders:write"]`, the backend decodes `roles: ["superadmin", "orders:write"]`.

To prevent that, the proxy has to remove every client-supplied occurrence of field `#15` before appending its own.

## Three ways to rewrite the body

I implemented three versions of the middleware.

### Full Protobuf decode

The baseline ([rewrite_protobuf.go](https://github.com/sudorandom/kmcd.dev/blob/main/content/posts/2027/omnibuf-api-gateway/go/internal/gateway/rewrite_protobuf.go)) is straightforward. The proxy inspects the request path in a switch statement to pick the concrete Go struct for `proto.Unmarshal`, assigns `UserMeta`, and calls `proto.Marshal`.

The cost isn't only CPU and allocations (remember, the proxy never inspects any of the 400 order items it decodes). The other annoying part is the switch statement. Every new backend API behind the gateway requires importing its generated Go package as a dependency of the proxy.

### Scanning with protowire

We only care about field `#15`. Go's Protobuf runtime ships a `protowire` package ([rewrite_protobuf.go](https://github.com/sudorandom/kmcd.dev/blob/main/content/posts/2027/omnibuf-api-gateway/go/internal/gateway/rewrite_protobuf.go)) that reads field tags and computes where each value ends, no struct unmarshaling required. For every field except `#15`, the middleware copies the raw byte range into the output buffer. At the end, it marshals the new `UserMetadata` into a temporary slice (one allocation, needed to compute the varint length prefix) and appends field `#15`.

That gets rid of the switch statement and backend schema imports, though performance still depends heavily on what's inside the message. Protobuf encodes each map entry, repeated message, and repeated string with its own field tag, as I covered in [Protobuf maps can be bigger than JSON](/posts/protobuf-maps-can-be-bigger-than-json/). My 400-item test order also has 40 tags and 30 fee map entries, so `protowire` reads **474 field tags** even though the proxy ignores every one of their values.

### Splicing with OmniBuf

In OmniBuf, an entire array or map is encoded as one field whose header includes the container's total byte length. To skip roughly 31 KB of `OrderItem` entries, `pos += byteLen` is enough. The proxy now reads **7 field headers** instead of 474.

Here is the implementation ([rewrite_omnibuf.go](https://github.com/sudorandom/kmcd.dev/blob/main/content/posts/2027/omnibuf-api-gateway/go/internal/gateway/rewrite_omnibuf.go)):

{{% render-code file="go/internal/gateway/rewrite_omnibuf.go" language="go" start="// start: omnibuf-splice" end="// end: omnibuf-splice" %}}

The same function handles both endpoints, and the only generated type it imports is `UserMetadata`. OmniBuf lets me fill in a container's length prefix after encoding its fields, so `UserMetadata` can be written directly into `dst` with no temporary slice. Given a pooled `dst` buffer with enough capacity, the rewrite doesn't allocate at all.

{{< diagram caption="Scanning a 400-item order to reach field #15: protowire walks 474 tags while OmniBuf jumps over each container." >}}
{{< image src="gateway-splice.svg" class="center" inline="true" >}}
{{< /diagram >}}

## Benchmarks

I ran the suite on an Apple M1 Pro (`go1.26.3`, `omnibuf-go v0.2.10`, `google.golang.org/protobuf v1.36.12`, median of 3 runs in [bench_test.go](https://github.com/sudorandom/kmcd.dev/blob/main/content/posts/2027/omnibuf-api-gateway/go/internal/gateway/bench_test.go)). The charts compare the pooled body rewrite (`BenchmarkRewritePooled`, lower is better):

{{< tabs default="Medium (40 items)" >}}
  {{< tab name="Small (2 items)" >}}
{{< chart sort="asc" unit="ns" >}}
{
  "type": "bar",
  "data": {
    "labels": [
      "OmniBuf Splice (0 allocs)",
      "Protobuf protowire (1 alloc)",
      "Protobuf Full Decode (53 allocs)"
    ],
    "datasets": [
      {
        "label": "SmallOrder Rewrite (ns/op)",
        "data": [75, 255, 2793],
        "backgroundColor": [
          "rgba(0, 168, 150, 0.88)",
          "rgba(245, 158, 11, 0.88)",
          "rgba(255, 84, 73, 0.88)"
        ],
        "borderWidth": 0
      }
    ]
  },
  "options": {
    "indexAxis": "y",
    "plugins": {
      "title": {
        "display": true,
        "text": "SmallOrder (2 items, ~0.4 KB): Pooled Rewrite (ns/op, lower is better)"
      },
      "legend": {
        "display": false
      }
    },
    "scales": {
      "x": {
        "type": "linear",
        "min": 0,
        "title": {
          "display": true,
          "text": "Time per request (ns)"
        }
      }
    }
  }
}
{{< /chart >}}
  {{< /tab >}}
  {{< tab name="Medium (40 items)" >}}
{{< chart sort="asc" unit="ns" >}}
{
  "type": "bar",
  "data": {
    "labels": [
      "OmniBuf Splice (0 allocs)",
      "Protobuf protowire (1 alloc)",
      "Protobuf Full Decode (399 allocs)"
    ],
    "datasets": [
      {
        "label": "MediumOrder Rewrite (ns/op)",
        "data": [109, 631, 18468],
        "backgroundColor": [
          "rgba(0, 168, 150, 0.88)",
          "rgba(245, 158, 11, 0.88)",
          "rgba(255, 84, 73, 0.88)"
        ],
        "borderWidth": 0
      }
    ]
  },
  "options": {
    "indexAxis": "y",
    "plugins": {
      "title": {
        "display": true,
        "text": "MediumOrder (40 items, ~3.6 KB): Pooled Rewrite (ns/op, lower is better)"
      },
      "legend": {
        "display": false
      }
    },
    "scales": {
      "x": {
        "type": "linear",
        "min": 0,
        "title": {
          "display": true,
          "text": "Time per request (ns)"
        }
      }
    }
  }
}
{{< /chart >}}
  {{< /tab >}}
  {{< tab name="Large (400 items)" >}}
{{< chart sort="asc" unit="ns" >}}
{
  "type": "bar",
  "data": {
    "labels": [
      "OmniBuf Splice (0 allocs)",
      "Protobuf protowire (1 alloc)",
      "Protobuf Full Decode (3,136 allocs)"
    ],
    "datasets": [
      {
        "label": "LargeOrder Rewrite (ns/op)",
        "data": [495, 3674, 144842],
        "backgroundColor": [
          "rgba(0, 168, 150, 0.88)",
          "rgba(245, 158, 11, 0.88)",
          "rgba(255, 84, 73, 0.88)"
        ],
        "borderWidth": 0
      }
    ]
  },
  "options": {
    "indexAxis": "y",
    "plugins": {
      "title": {
        "display": true,
        "text": "LargeOrder (400 items, ~33 KB): Pooled Rewrite (ns/op, lower is better)"
      },
      "legend": {
        "display": false
      }
    },
    "scales": {
      "x": {
        "type": "linear",
        "min": 0,
        "title": {
          "display": true,
          "text": "Time per request (ns)"
        }
      }
    }
  }
}
{{< /chart >}}
  {{< /tab >}}
{{< /tabs >}}

495 ns is a nice microbenchmark number, though how much does it matter in an HTTP proxy? An HS256 JWT check ([jwt.go](https://github.com/sudorandom/kmcd.dev/blob/main/content/posts/2027/omnibuf-api-gateway/go/internal/auth/jwt.go)) takes about 2.5 us on my laptop on its own. I added two more benchmarks: JWT verification with unpooled rewrite buffers, and a full HTTP round-trip over loopback through the proxy to the backend.

| Benchmark | `ProtobufFull` | `ProtobufProtowire` | `OmniBufSplice` |
| :--- | ---: | ---: | ---: |
| **Pooled rewrite**, SmallOrder (2 items) | 2,793 ns (53 allocs) | 255 ns (1 alloc) | **75 ns (0 allocs)** |
| **Pooled rewrite**, MediumOrder (40 items) | 18,468 ns (399 allocs) | 631 ns (1 alloc) | **109 ns (0 allocs)** |
| **Pooled rewrite**, LargeOrder (400 items) | 144,842 ns (3,136 allocs) | 3,674 ns (1 alloc) | **495 ns (0 allocs)** |
| **JWT + unpooled rewrite**, MediumOrder | 22,009 ns (425 allocs) | 3,792 ns (27 allocs) | **3,117 ns (24 allocs)** |
| **JWT + unpooled rewrite**, LargeOrder | 152,841 ns (3,162 allocs) | 10,063 ns (27 allocs) | **7,540 ns (24 allocs)** |
| **Loopback HTTP E2E**, MediumOrder | 193.9 us (1,006 allocs) | 172.7 us (607 allocs) | **166.4 us (482 allocs)** |
| **Loopback HTTP E2E**, LargeOrder | 553.1 us (6,427 allocs) | 401.1 us (3,291 allocs) | **352.5 us (2,355 allocs)** |

I probably wouldn't bother with any of this for the 2-item order. A couple of microseconds shaved off a 170+ us HTTP request won't show up anywhere.

For the 400-item order, serialization takes up enough time that it shows up over HTTP too. Even though the isolated rewrite drops from 144,842 ns to 495 ns (with `protowire` at 3,674 ns, already ~40x faster than unmarshaling), the full loopback HTTP request only goes from 553 us to 353 us.

You can run the tests, the CLI demo ([cmd/demo/main.go](https://github.com/sudorandom/kmcd.dev/blob/main/content/posts/2027/omnibuf-api-gateway/go/cmd/demo/main.go)), and the benchmarks from `go/`:

```bash
go test -race -v ./...
go run ./cmd/demo
go test -run='^$' -bench=. -benchmem -benchtime=500ms -count=3 ./internal/gateway
```

## Enforcing field #15 in CI

This proxy depends on field `#15` always being `UserMetadata` on every request message. If someone adds `string discount_code = 15;` to a new endpoint, the proxy will silently overwrite it.

This seemed like a good excuse to write a custom Buf lint rule. I built the plugin with `buf.build/go/bufplugin` ([main.go](https://github.com/sudorandom/kmcd.dev/blob/main/content/posts/2027/omnibuf-api-gateway/go/cmd/buf-plugin-gateway-meta/main.go), tested via `checktest` in [main_test.go](https://github.com/sudorandom/kmcd.dev/blob/main/content/posts/2027/omnibuf-api-gateway/go/cmd/buf-plugin-gateway-meta/main_test.go)) and added it to [buf.yaml](https://github.com/sudorandom/kmcd.dev/blob/main/content/posts/2027/omnibuf-api-gateway/go/buf.yaml):

{{% render-code file="go/buf.yaml" language="yaml" %}}

The `REQUEST_USER_METADATA_FIELD_15` rule checks that every `*Request` message defines field `#15` as a singular `gateway.v1.UserMetadata` and never uses `UserMetadata` on another field number. If someone adds a conflicting field `#15`, `buf lint` fails the build:

```bash
$ buf lint
proto/gateway/v1/promo.proto:6:3:Field 15 ("discount_code") on request message "ApplyPromoRequest" must have singular type gateway.v1.UserMetadata. (go)
```

---

Even if you stick with Protobuf, `protowire` gave me a 40x speedup on the 400-item order with the same wire format and no backend changes. Still, why should the number of items in an order affect how long it takes a proxy to set `UserMetadata`? That question is a big reason I gave arrays and maps their own length-prefixed wire types in OmniBuf (documented at [omnibuf.com](https://omnibuf.com)).
