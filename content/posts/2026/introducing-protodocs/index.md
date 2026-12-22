---
title: "Introducing ProtoDocs"
date: "2026-06-23T10:00:00Z"
categories: ["article", "project"]
tags: ["protobuf", "grpc", "connectrpc", "documentation", "golang", "rpc"]
description: "A protobuf-first documentation browser for APIs that need clearer generated docs."
cover: "cover.svg"
images: ["/posts/introducing-protodocs/cover.png"]
featuredalt: "A stylized ProtoDocs interface showing protobuf files, services, messages, and RPC calls."
featuredpath: "date"
slug: "introducing-protodocs"
type: "posts"
devtoSkip: true
canonical_url: https://kmcd.dev/posts/introducing-protodocs/
---

Protocol Buffers are great for defining API contracts. The tooling is mature, the compatibility story is solid, and the schemas are super precise. Documentation, though... that part has always been rough. Ever tried handing generated Protobuf docs to an API consumer? Yeah, you know the gap I'm talking about.

Most existing doc generators put you in a weird spot. Some dump out complete reference pages that nobody actually wants to read. Others only start looking decent after you spend a week writing custom templates and glue scripts that you now have to maintain forever. So people give up and just link straight to the `.proto` files in GitHub. That works fine if you already live and breathe Protobuf, and it's pretty unfriendly for everyone else.

That exact annoyance is why I built [protoc-gen-connect-openapi](https://github.com/connectrpc/protoc-gen-connect-openapi) a while back. OpenAPI has great site generators like Redocly and Swagger UI, so converting [Connect APIs](https://connectrpc.com) into OpenAPI was a practical shortcut, and honestly it still works well. Still, it always felt slightly roundabout to start with Protobuf, translate everything into a completely different schema format, and then generate docs from the translation.

I wanted to skip the middleman: start from Protobuf, keep the actual schema front and center, and still end up with a doc site I wouldn't be embarrassed to share. So I built **[ProtoDocs](https://protodocs.dev/)**.

{{< figure src="eliza-sshot.png" caption="A screenshot of the ProtoDocs interface showing protobuf files, services, messages, and RPC calls.">}}

## Protobuf-first documentation

ProtoDocs is a web-based documentation browser built directly around Protocol Buffers. It follows the actual Protobuf data model: files, packages, services, RPCs, messages, enums, fields, oneofs, options, and comments.

What do I mean by "protobuf-first"? Mainly that the schema itself is the interface. I genuinely think `.proto` syntax is cleaner and easier to read than a giant pile of nested OpenAPI JSON or YAML. ProtoDocs renders the highlighted Protobuf source directly, then layers interactive tooltips right on top of keywords, field names, type references, and custom options. You get to read the real schema and click around inside it at the same time.

Just for fun (and to dogfood it), ProtoDocs defines its own configuration as a Protobuf schema, which means it generates its own config docs. You can poke around the config options live on [protodocs.dev](https://protodocs.dev/#/files/protodocs/v1/config.proto). The whole idea is to make Protobuf docs readable and navigable directly, so you don't have to convert your API into OpenAPI first just to get a nice browser.

## What it does

You can explore a schema from a few different angles depending on what you're looking for.

On the browsing side, there's a directory tree for files and packages that collapses shared path prefixes, which makes large proto repos way less painful to scan. You can click into services and RPC methods to check unary and streaming signatures along with custom method options, or drill down into messages, enums, oneofs, nested types, comments, and custom options. The source view highlights the Protobuf syntax and attaches keyword tooltips in case someone needs a refresher on what a piece of syntax means. And you get real IDE-style navigation too: jump to definitions, find references across all loaded files, and pin type tooltips so you can inspect a field's type or see where it's used and not lose your place.

Then there's the interactive side. A "Try it out" panel lets you fire live requests right from the browser over Connect, [gRPC-Web](https://github.com/grpc/grpc-web), or proxied [gRPC](https://grpc.io), including streaming calls. If CORS gets in your way, ProtoDocs can tunnel browser traffic over a WebSocket proxy straight to your backend. As you tweak request fields in the panel, it also builds matching CLI snippets for Connect, grpcurl, and `buf curl`, which is handy when you want to copy a working request into your terminal and share it with a teammate.

You can load schemas in a few ways: pre-built descriptor sets from buf or protoc, live server reflection, or an in-memory Go registry in embedded mode.

## Built for Connect, but not only Connect

I designed ProtoDocs with ConnectRPC servers at the top of my mind. A single Connect server speaks Connect, gRPC, and gRPC-Web on the same surface, which makes browser exploration way simpler and keeps the interactive client faithful to the real RPC contract.

Right now, the request panel handles Connect, gRPC-Web, and gRPC (via proxy mode). That said, the documentation browser itself only cares about Protobuf descriptors, so you can browse any Protobuf schema you want even if you never touch Connect. The interactive request side is just where ConnectRPC servers feel the nicest.

{{< figure src="eliza-tryitout-sshot.png" caption="A screenshot of the ProtoDocs request panel for trying RPC calls from the browser.">}}

## Three ways to run it

There are three main ways to deploy ProtoDocs, depending on how you host things: as a plain static website, as a site backed by a small proxy, or embedded straight inside a Go server.

### Static website

The simplest option is dropping the built frontend onto Nginx, S3, Netlify, GitHub Pages, or whatever static host you like, and pointing it at one or more descriptor files. That's all you need for browsable docs.

Because there's no backend in this mode, the "Try it out!" panel sends requests directly from the browser to your API server. Just make sure that server has CORS enabled for live requests.

{{< d2 width="100%" max-height="70vh" >}}
direction: down

ui: ProtoDocs UI

service: gRPC-Web / Connect Endpoint

ui -> service: Direct RPC, requires CORS
{{< /d2 >}}

### Website with a small backend

You can also run ProtoDocs behind a small backend proxy. Browser requests and streaming calls tunnel through that proxy over WebSockets, and the backend translates and forwards them to gRPC, gRPC-Web, or Connect services. That sidesteps CORS headaches completely.

{{< d2 width="100%" max-height="70vh" >}}
direction: down

ui: ProtoDocs UI

proxy: HTTP and WebSocket Proxy

service: gRPC / Connect / gRPC-Web

ui -> proxy: Proxy RPC and streams, WebSockets
proxy -> service: Translate and forward, HTTP/2
{{< /d2 >}}

This is probably the sweet spot for internal developer portals where "open the docs and hit the API" just needs to work out of the box.

### Embedded Go handler

There's also a Go package so you can mount ProtoDocs right inside an existing HTTP server. You get the docs UI, automatic descriptor loading from the Go protobuf registry, and the proxy path all in one binary. Got a Go service already serving Connect or gRPC? Mount the handler alongside it and your service documents itself, with no separate docs site to deploy or keep in sync.

It only takes a few lines to wire up:

```go
handler, err := protodocs.NewHandler(protodocs.Config{
    Title:    "My Service Documentation",
    LogoText: "My Service",
    Registry: protoregistry.GlobalFiles,
    Prefix:   "/docs/",
})
if err != nil {
    log.Fatal(err)
}

http.Handle("/docs/", handler)
```

## Themes, source, and sharp edges

ProtoDocs ships with light, dark, and cyberpunk themes (yes, cyberpunk) that can follow your system setting or be toggled manually. Between source views, markdown comments, structured options, package trees, service lists, search, and linked types, the goal is pretty simple: someone should be able to understand an API and never have to clone a repo, hunt down the right proto folder, or trace imports in their head.

Fair warning, it's still early days for the project. There are definitely bugs lurking around, and bits of the UI and runtime behavior will change once more people put weird real-world schemas through it. Still, it's far enough along that I'd love for people to kick the tires, tell me what's confusing, and throw whatever cursed `.proto` files they have at it to see what breaks. Hit a sharp edge, have layout feedback, or want to send a fix? Open an issue or a PR on GitHub.

## Try it

There's a live demo up at **[protodocs.dev](https://protodocs.dev/)**.

{{< github-repo repo="sudorandom/protodocs" description="A protobuf-first documentation browser for APIs that need clearer generated docs." >}}

Give it a spin on your ConnectRPC, gRPC-Web, or descriptor-heavy Protobuf project and let me know where it falls over.
