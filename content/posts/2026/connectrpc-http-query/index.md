---
title: "It's Time for ConnectRPC to Adopt HTTP QUERY"
description: "HTTP QUERY is standardized in RFC 10008. Here is why ConnectRPC should adopt QUERY alongside GET for cacheable, body-carrying unary RPCs."
date: "2026-07-28T10:00:00Z"
tags: ["connectrpc", "http", "networking", "api", "protobuf", "golang"]
categories: ["Backend Engineering"]
slug: "connectrpc-http-query"
cover: "cover.svg"
images: ["/posts/connectrpc-http-query/cover.svg"]
type: "posts"
devtoSkip: true
---

HTTP QUERY is officially a standard now in [RFC 10008](https://datatracker.ietf.org/doc/html/rfc10008). Finally! Anyone who has spent time designing schema-first APIs has bumped into this exact annoyance: you have a read-only request with a big, structured filter payload, and you want to cache it, so you end up doing weird hacks to squeeze it into an HTTP GET.

ConnectRPC is in a really good spot to actually use this. Connect already tries to behave like normal HTTP and not fight against the web. It supports HTTP GET for side-effect-free unary RPCs so CDNs and proxies can cache responses, which is awesome in theory. In practice, GET forces all that structured request data into query parameters.

I think ConnectRPC should add QUERY as the body-carrying sibling to GET for those same side-effect-free unary calls. Sure, CDN and proxy caching for QUERY is going to take a while to mature across the wider web. Even before that happens, the wire format is just cleaner right now: structured data belongs in a request body, not crammed into a URL.

### Why Connect Got It Right

One of the smartest calls the Connect protocol made was leaning into standard HTTP semantics. Traditional gRPC insists on HTTP/2 and leans heavily on trailing headers, which makes a lot of normal web infrastructure unhappy. Connect skips all that extra stuff and maps onto the HTTP stack most teams already run.

That pays off in day-to-day operations in a bunch of boring, super practical ways. Errors map to real HTTP status codes, so your regular metrics and dashboards work with zero special gRPC proxy magic. Compression uses plain `Content-Encoding` headers like gzip or brotli that your stack already understands. There are no HTTP trailers, so traffic sails right through regular load balancers and HTTP/1.1 proxies. On the Go side, it plugs straight into `net/http`, which means all your normal middleware and observability hooks just work.

Connect already takes this HTTP alignment a step further: any unary RPC marked with `NO_SIDE_EFFECTS` in Protobuf can be called over HTTP GET. That lets a CDN or reverse proxy cache the response. Pretty neat!

### The Problem with GET and Query Parameters

Here's the catch. To make GET work with arbitrary Protobuf messages, Connect has to jump through some pretty awkward hoops. GET request bodies have no defined semantics in HTTP, and intermediate proxies either ignore them or drop them outright. So Connect has no choice but to shove the entire structured payload into the query string.

For a tiny JSON request, the client serializes the message, URL-encodes the whole thing, and sticks it on the end of the URL:

```http
GET /connectrpc.greet.v1.GreetService/Greet?connect=v1&encoding=json&message=%7B%22name%22%3A%22Buf%22%7D HTTP/1.1
Host: demo.connectrpc.com
```

Turn on binary Protobuf or compression and it gets even uglier, because now you need base64 encoding and extra query flags just to tell the server what it's looking at. Once you start putting real payloads into URLs, a few production headaches show up immediately.

First, URLs blow up fast. A non-trivial search filter or batch lookup can easily slam into the max URL length limits on load balancers, reverse proxies, and older browsers. Second, query strings leak everywhere. Standard [Nginx](https://nginx.org/) and [Apache](https://httpd.apache.org/) access logs, WAF dashboards, and observability tools record the full URL in plain text by default. Put anything even slightly sensitive inside a filter object, and suddenly your team is writing fragile regex rules to scrub access logs. Which is annoying. And on top of all that, clients and servers now have to carry a whole separate serialization code path exclusively for GET requests. Every other unary RPC works one way, and GET gets its own special-case branch.

### HTTP QUERY to the Rescue

HTTP QUERY finally gives us the method shape the web has been missing. Semantically, it's safe and idempotent, just like GET. Mechanically, it looks like POST and carries a normal request body.

Wait... so for ConnectRPC, that means we can just throw out the entire query-parameter encoding dance? Yep. A QUERY request looks identical to a unary POST request on the wire, with the payload sitting right in the body as `application/json` or `application/proto`.

Here's what a JSON-based QUERY request would look like:

```http
QUERY /connectrpc.greet.v1.GreetService/Greet HTTP/1.1
Host: demo.connectrpc.com
Content-Type: application/json
Connect-Protocol-Version: 1

{"name":"Buf"}
```

And the binary Protobuf version:

```http
QUERY /connectrpc.greet.v1.GreetService/Greet HTTP/1.1
Host: demo.connectrpc.com
Content-Type: application/proto
Connect-Protocol-Version: 1

<binary protobuf>
```

That's the whole win right there. Connect gets to reuse the exact same unary POST body encoding it already has, and nobody has to maintain a weird query-string serializer just to make a safe read call.

### Caching Demands QUERY-Aware Infrastructure

Okay, before anyone gets too excited about instant CDN caching, there's a catch. From a caching perspective, QUERY isn't just "GET with a body." Under RFC 10008, a cache has to factor the request body (plus the usual metadata) into the cache key.

Most HTTP caches today only look at request metadata: the method, scheme, host, path, query string, and maybe a few headers. To actually cache QUERY responses, proxies, gateways, and CDNs have to read and hash the request body too. Until the major CDNs roll out documented, first-class support for body-aware cache keys, you should treat QUERY caching as experimental anywhere outside infrastructure you control yourself.

### The Browser Story

Browsers will take a little care, mostly because of CORS. QUERY isn't a CORS-safelisted method, so cross-origin browser calls will trigger a preflight check, and your server or gateway has to explicitly allow it. Honestly, that's barely a hurdle for Connect-Web apps. Most Connect-Web deployments already have custom CORS rules for protocol headers, content types, and credentials anyway.

Once that preflight header is in place, web clients get a super clean way to handle search forms, filtered tables, reporting queries, and batch reads. No more URL-encoding JSON blobs into query strings and hoping they stay under an 8 KB limit.

### A Pragmatic Rollout Strategy

Obviously, we can't flip a switch tomorrow and expect a brand-new HTTP verb to cruise through every corner of the public internet. The web is full of cranky middleboxes, corporate firewalls, load balancers, and managed WAFs that see an unfamiliar method name and immediately reject it as malformed. That's just reality for a while.

On the server side, though, things are a lot friendlier than you might guess. Plenty of modern HTTP servers accept arbitrary method strings with zero complaints. You can test this right now against [httpbin.io](https://httpbin.io):

```bash
$ curl -X QUERY https://httpbin.io/status/200 -w "%{http_code}"
200
```

Just to prove the server isn't doing anything special for QUERY, you can throw literally any made-up verb at it:

```bash
$ curl -X YEET https://httpbin.io/status/200 -w "%{http_code}"
200
```

Obviously, a 200 response for YEET doesn't mean the internet is RFC 10008 compliant. It does show that the server application layer isn't the bottleneck. The real slog is getting proxies, caches, and client libraries to actually understand what QUERY means.

So the best early places to use QUERY are paths where you control every hop: internal service-to-service calls, or browser APIs sitting behind an API gateway you configure yourself. Connect is a great testing ground here because it can offer QUERY as an opt-in transport option while the rest of the networking world catches up.

### What QUERY Should Not Replace Yet

Even though QUERY is a much nicer fit for structured reads, we shouldn't get carried away and rip out everything else.

* GET still makes total sense for tiny, URL-friendly requests. Simple payloads that fit cleanly in a query string already get mature browser behavior, out-of-the-box CDN caching, and easy copy-paste debugging.
* POST is still the universal fallback. Anything with side effects belongs on POST, and any traffic that has to survive grumpy legacy proxies is safer on POST too.
* QUERY should start out strictly opt-in for unary RPCs marked `NO_SIDE_EFFECTS`. Both server and web clients should be able to turn it on explicitly, with clear docs covering CORS setup, gateway config, and cache behavior.

RFC 10008 finally gave HTTP a proper way to send a safe request with a body. ConnectRPC is already built around embracing HTTP as it actually evolves, so adding QUERY support feels like the obvious next step.
