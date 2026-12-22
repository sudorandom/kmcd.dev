---
categories: ["tutorial"]
tags: ["api", "protobuf", "grpc", "openapi", "avro", "thrift", "trpc", "connectrpc", "graphql", "twirp"]
date: "2026-04-28"
description: "Why contract-first APIs using Protobuf, OpenAPI, and gRPC beat ad-hoc endpoints, and how shared schemas simplify code generation across teams."
cover: "cover.svg"
images: ["/posts/api-contracts/cover.svg"]
title: "Building APIs with Contracts"
slug: "api-contracts"
type: "posts"
devtoId: 1815913
devtoPublished: true
devtoSkip: false
canonical_url: https://kmcd.dev/posts/api-contracts/
mastodonID: "112277335329654214"
---

{{< disclaimer >}}
This article was originally published in April 2024. It was republished in April 2026 after some significant editing and modernization.
{{< /disclaimer >}}

We have all lived through some version of this bug: someone on the backend renames `userId` to `user_id`, merges the PR, and ships it. Nothing failed in CI. No compiler complained. Ten minutes later, checkout is completely broken in production because the frontend was still looking for `userId` and quietly got `undefined`.

Ad-hoc JSON APIs fail like this all the time. Fields drift, docs go stale, and frontend and backend teams end up arguing over whose payload is "right." **Contract-based APIs** avoid that whole mess: you write the schema first in a formal spec, and both the client and server are generated from (or validated against) that exact same file.

## Why bother with a formal contract?

Once both sides agree on a shared schema file, a lot of everyday friction just disappears. Nobody has to dig through backend controller code or ping someone on Slack to figure out whether a field is a string, an integer, or nullable. The contract doubles as documentation that actually stays in sync with the code, because the code comes straight from it.

You also stop writing the same boring HTTP glue code over and over. Most contract-first tooling generates typed client and server stubs for you, so you spend your time on actual business logic. Best of all, breaking changes blow up during compilation or CI, not in front of real users on a Friday afternoon.

## Protobuf: the binary option

A huge chunk of contract-based APIs today are built on [**Protocol Buffers (protobuf)**](https://protobuf.dev/), a language-neutral schema language and binary wire format.

JSON is great because any human can read it straight off the wire. Protobuf gives up that human-readability in exchange for smaller payloads, much faster parsing, and code generation in pretty much every language you would ever want to use. The clever part is those field numbers (`= 1`, `= 2`) in the schema below. On the wire, Protobuf identifies fields by number, not by name. That makes backward and forward compatibility fairly painless: you can add new fields and older clients will keep humming along, ignoring the numbers they don't recognize. (Just never reuse an old field number for a different type.)

The tradeoff is real, though. You can't just open your browser's network tab and read raw binary payloads anymore. You end up installing browser extensions like the gRPC-Web or Connect dev tools to decode traffic, plus wiring up an extra build step to compile your `.proto` files.

Here is a simple `.proto` file defining a user and an address:

```protobuf
syntax = "proto3";

message User {
  string name = 1;
  int32 id = 2;
  string email = 3;
  Address address = 4;
}

message Address {
  string street = 1;
  string city = 2;
  string state = 3;
  string zip = 4;
}
```

Short, readable, and completely clear about the shape of the data.

## gRPC and action-oriented APIs

**gRPC (gRPC Remote Procedure Call)** sits on top of Protobuf and turns those message definitions into actual RPC endpoints with generated clients for each language.

### Services and request/response types

We can add a `UserService` right into our `.proto` file with methods for managing users:

```protobuf
syntax = "proto3";

service UserService {
  rpc CreateUser(CreateUserRequest) returns (User) {}
  rpc GetUser(GetUserRequest) returns (User) {}
}

message CreateUserRequest {
  User user = 1;
}

message GetUserRequest {
  int32 id = 1;
}
```

Here is a quick mental model for how this differs from REST: REST is resource-oriented (URLs plus HTTP verbs), while gRPC is action-oriented (explicit method names). Nobody reading this spec has to decode whether `POST` to some nested path means "create," "update," or "trigger a job." `CreateUser` creates a user. `GetUser` gets one.

Even better, these method names are [greppable](https://en.wiktionary.org/wiki/greppable). You can locate every caller of `CreateUser` across six repositories in two seconds. Good luck doing the same thing when one service calls `/users/${id}` and another builds the URL from three string constants.

### Server Reflection

One genuinely handy feature in the gRPC world is **Server Reflection**. Tools like Postman or grpcurl can ask a running server what services and methods it supports at runtime. That way you don't have to hunt down and share `.proto` files just to poke at an endpoint (assuming someone remembered to turn reflection on, anyway).

## Distributing API contracts

You can write a `.proto` file in ten minutes. The harder part is getting that file into the hands of both the frontend and backend teams.

In practice, teams usually land on one of three setups. Monorepos are the simplest: frontend, backend, and `.proto` files all live in one repo, so everyone shares the exact same source of truth. Teams with separate repositories often run codegen in CI/CD and publish generated SDKs as internal NPM, Maven, or Go packages. The third option is a dedicated schema registry like the [Buf Schema Registry](https://buf.build/), which handles versioning and distributing Protobuf definitions across an org so you aren't copy-pasting `.proto` files between repos.

## What about public APIs?

Strict RPC contracts used to be a rough sell for public-facing APIs. Tell a third-party developer to download a `.proto` file and wire up a gRPC client and they will probably just close the tab. External users want regular HTTP and JSON.

[**ConnectRPC**](https://connectrpc.com/) solves this pretty cleanly. You still define your API in Protobuf, and ConnectRPC automatically serves endpoints that speak standard HTTP/1.1 and JSON alongside gRPC. You write the contract once and get both protocols out of the box.

This also fixes the local debugging headache. You can run JSON during local development so your browser's network tab is completely readable, then switch over to binary in production. External callers can still hit your endpoints with plain curl and read normal JSON responses. And since the source of truth is still Protobuf, ecosystem plugins can generate an OpenAPI spec and Swagger UI straight from your `.proto` files. Your backend stays strict and contract-driven, and outside developers never have to touch a `.proto` file unless they want to.

## Alternatives

Protobuf and gRPC are my usual go-to, though plenty of other contract-based tools exist depending on your stack:

* [OpenAPI (Swagger)](https://www.openapis.org/) brings contracts to RESTful HTTP APIs. The catch is that OpenAPI specs love to drift away from reality when teams bolt them on manually after the fact. To keep them honest, you really want a framework like FastAPI in Python or tsoa in Node that generates the spec straight from your code (or generates your server code from the spec).
* [GraphQL](https://graphql.org/) is probably the most familiar contract-first setup for frontend teams. Its strongly typed schema spells out everything available, and unlike gRPC's fixed responses, the client asks for the exact fields it wants.
* [Twirp](https://twitchtv.github.io/twirp/) came out of Twitch as a lightweight RPC framework built on Protobuf and HTTP/1.1. It feels a lot like ConnectRPC, just stripped down to the basics. It skips HTTP/2 and streaming entirely, which is nice if full gRPC feels like overkill.
* [Thrift](https://thrift.apache.org/) started at Facebook and works in a similar vein to Protobuf as a language-neutral contract and RPC system. You still run into it pretty often in big data stacks.
* [tRPC](https://trpc.io/) skips separate schema files and defines your API types directly in TypeScript, sharing them between client and server (often paired with Zod for runtime validation). It feels awesome inside an all-TypeScript codebase, though you lose language-agnostic safety the second a Go or Python service joins the party.
* [Avro](https://avro.apache.org/) pairs JSON-like schemas with a compact binary format and shows up everywhere in Apache Kafka pipelines. It handles schema evolution differently from Protobuf (often shipping the schema right alongside the data), which works well for dynamic streaming setups.

## When NOT to use API contracts

Strict contracts come with real overhead, and there are plenty of times I would skip them. On a weekend prototype or an early MVP where the data model changes five times before lunch, code generation and schema discipline just slow you down. Same goes for a simple public API if you aren't using a hybrid tool like ConnectRPC; plain JSON over REST is still the easiest thing for third-party developers to call.

Tooling maturity matters too. A solid gRPC or Protobuf setup takes decent CI/CD plumbing and a team that doesn't mind maintaining build steps, generated code, and backward-compatible schema changes. Stick to whatever is fast and familiar while your project is small. Once multiple teams depend on your API and keep breaking each other every sprint, that is when a real contract stops feeling like extra bureaucracy and starts saving your sanity.
