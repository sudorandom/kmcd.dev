---
categories: ["article"]
tags: ["connectrpc", "grpc", "protobuf", "api", "rpc", "golang", "http3", "openapi"]
date: "2026-05-05T10:00:00Z"
description: "Reflecting on two years of ConnectRPC: How it evolved from a gRPC alternative to a complete API ecosystem."
cover: "cover.svg"
images: ["/posts/connectrpc-where-is-it-now/cover.svg"]
featuredalt: ""
featuredpath: "date"
linktitle: ""
title: "ConnectRPC: Where is it now?"
slug: "connectrpc-where-is-it-now"
type: "posts"
devtoSkip: true
canonical_url: https://kmcd.dev/posts/connectrpc-where-is-it-now/
---

Two years ago, I wrote [Making gRPC more approachable with ConnectRPC](/posts/connectrpc/). Back then, ConnectRPC felt like the scrappy newcomer trying to get rid of the "gRPC tax" by speaking regular HTTP/1.1 and JSON with no extra proxy in the way.

A lot has happened since then. At this point, ConnectRPC sits at the middle of a whole toolchain that makes old-school `protoc` setups feel ancient. Even big shops like Anthropic run it in production for their SDKs, and they even maintain [their own ConnectRPC library in Rust](https://github.com/anthropics/connect-rust).

So let's do a quick tour of where things stand now, from Buf Remote Plugins, Protobuf SDKs, and native HTTP/3 to FauxRPC and real IDE tooling.

## Code Generation

One of my loudest complaints in [Working with Protobuf in 2024](/posts/working-with-protobuf-in-2024/) was the local plugin version matrix from hell. You had to get everyone on a team to install the exact same versions of `protoc`, `protoc-gen-go`, and five other plugins, which was a miserable onboarding ritual. One teammate would be two patch versions behind, the generated code would drift, and CI would blow up in some weird way that took twenty minutes to untangle.

Honestly, I'm so glad that era is mostly over. Buf Remote Plugins killed off the "works on my machine" `protoc` nightmare. You point `buf.gen.yaml` at remote plugins hosted on the [Buf Schema Registry (BSR)](https://buf.build), and you get deterministic code generation with zero local plugin installs.

```yaml
# buf.gen.yaml in 2026
version: v2
plugins:
  - remote: buf.build/connectrpc/go:v1.19.1
    out: gen/go
    opt: paths=source_relative
  - remote: buf.build/protocolbuffers/go:v1.34.1
    out: gen/go
    opt: paths=source_relative
```

That also means your CI pipeline doesn't need some giant custom Docker image stuffed with compiled binaries anymore. You just install the `buf` CLI. A new hire clones the repo, runs one command, and they're off to the races. It's the kind of boring reliability we probably should have had ten years ago.

## First-Class IDE Support

For the longest time, `.proto` files felt like coding in a glorified Notepad. Every other language had real editor intelligence, and Protobuf folks were just out of luck.

That finally changed in early 2026 when Buf shipped a real Language Server Protocol (LSP) server for Protobuf. It lives right inside the `buf` CLI, so whether you're in VSCode or Neovim, go-to-definition and find-references actually work now.

It's workspace-aware too. You can cmd-click an imported message from a third-party dependency and jump right into the definition from the BSR, and you don't have to sync files by hand. It also flags syntax mistakes and duplicate modifiers right in the editor before you bother running a build. No more flipping to the terminal, running codegen, reading an error, and flipping back twenty times a day.

## Format, Lint, and Breaking Changes

The Buf CLI also brings guardrails that stop a codebase from turning into a pile of legacy debt overnight.

Anyone who has sat through a PR review where two people leave ten comments arguing about `camelCase` versus `snake_case` will appreciate `buf fmt` and `buf lint`. They end the bikeshedding on the spot. Run the tool, accept the formatting, move on to real work.

The real MVP for me, though, is `buf breaking`. In a microservices setup, accidentally deleting a field or changing a field's type in a shared schema is a super fast way to ruin someone's weekend. Hook `buf breaking` into CI and it diffs your current schema against previous commits automatically. Destructive changes get caught before they ever touch main, and nobody has to play human compiler on every `.proto` diff.

## Data Validation

Request validation has always been one of those tedious chores everyone hates. Nobody wants to repeat `if req.Age < 0` or `if req.Email == ""` across every handler. It's boring, noisy, and super easy to mess up.

[protovalidate](https://protovalidate.com/) (which hit v1.0 recently) puts those rules straight into your `.proto` files. Because it's powered by Google's Common Expression Language (CEL), you aren't limited to basic null checks either. You can write cross-field expressions right in the schema, like making sure a start date always comes before an end date.

Drop the `protovalidate` interceptor into your server, and bad requests get rejected before your handler logic ever sees them. The real "wait, that's awesome" part happens on the frontend, though. Your TypeScript client can evaluate those exact same rules in the browser before a request even hits the network. You don't have to maintain a second Zod or Yup schema that slowly drifts away from the backend anymore. One schema, enforced on both sides.

## Docs and Mocks

Back in the day, it was awkward to hand someone a gRPC endpoint because you couldn't just paste a cURL command into Slack and expect them to try it. ConnectRPC fixed that core annoyance by supporting plain HTTP/1.1 and JSON. Still, if we wanted these services to feel as approachable as regular REST APIs, the documentation story needed to catch up. That's why I spent a good chunk of 2024 building [**protoc-gen-connect-openapi**](/posts/protoc-gen-connect-openapi/).

At this point, [Self-Documenting Connect Services](/posts/self-documenting-connect-services/) are pretty much my default setup. Since ConnectRPC drops the binary framing on unary calls and returns real HTTP status codes, you can generate an OpenAPI spec directly from your Protobuf files. Stick a Swagger UI right onto your server, let external callers poke at it with JSON, and keep your strict internal schemas intact.

We've also made a huge dent in the classic "frontend is blocked waiting for the backend" problem. [**FauxRPC**](/posts/fauxrpc/) reads your Protobuf descriptors and boots up a mock server in seconds. Pair it with [**protovalidate**](/posts/fauxrpc-protovalidate/), and the generated fake responses are realistic enough to actually build a UI against. Some teams even run [FauxRPC in Testcontainers](/posts/fauxrpc-testcontainers/) for integration tests, which beats trying to keep a fragile staging backend alive for every CI run.

## Why gRPC-Web Failed

To see why ConnectRPC took over on the frontend, it helps to look back at how gRPC tried to reach browsers in the first place. Native gRPC depends on HTTP/2 trailers to send status codes, and browsers just don't expose trailers to JavaScript. So out of the box, gRPC simply didn't work in a browser.

The official workaround was gRPC-Web. On paper, it did what it set out to do: you could finally invoke gRPC endpoints from frontend code. Mission accomplished, sort of.

There's a huge gap between "technically works" and "people actually enjoy using it." gRPC-Web never really caught on, and honestly it isn't hard to see why. Start with the ops overhead: you had to stick a separate translating proxy (usually Envoy) in front of your backend just to turn browser requests into real gRPC. Every single project had to pay that extra infrastructure tax on day one.

And on top of that, it kept the most maddening quirk of gRPC intact. Every single response came back as **200 OK**, even when the server blew up or the record didn't exist. What a bizarre choice! That immediately broke how observability works on the web. Regular load balancer metrics, standard browser dev tools, generic APMs... none of them could tell if your site was actually healthy. You needed specialized, protocol-aware extensions just to do basic debugging. If I have to install a dedicated "gRPC-aware" network inspector just to figure out why a login request failed, I don't think it earned the "Web" in gRPC-Web.

ConnectRPC threw out the proxy requirement completely and fixed the HTTP story at the same time. A unary JSON call in Connect looks and behaves like a normal REST request. Can't find a resource? You get a real **404 Not Found**, and your existing monitoring stack understands it immediately. Frontend engineers get the normal browser debugging workflow they expect, and backend teams still get strict, typed contracts.

## Why it's my default choice

Back in 2024, ConnectRPC was mostly a pitch for making gRPC less painful. Today, the wire protocol itself barely crosses my mind. I get typed schemas, deterministic codegen, validation, docs, and mocks, all with none of the old "gRPC tax."

I know a lot of teams are still hand-rolling JSON REST APIs or fighting with old gRPC-go stubs and Envoy sidecars. Honestly, the tooling has come a long way since the last time you looked. It's worth giving it another shot.
