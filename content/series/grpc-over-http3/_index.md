---
title: "gRPC over HTTP/3"
titleIcon: "fa-bolt"
subtitle: "Exploring gRPC, ConnectRPC, and HTTP trailers over QUIC and HTTP/3 in Go."
description: "Articles exploring how to run gRPC and ConnectRPC over HTTP/3 and QUIC in Go, including HTTP trailer support in quic-go."
---

This series documents my experiments running gRPC and ConnectRPC services over HTTP/3 and QUIC in Go, from initial workarounds for missing HTTP trailer support to upstreaming trailer support into `quic-go`.
