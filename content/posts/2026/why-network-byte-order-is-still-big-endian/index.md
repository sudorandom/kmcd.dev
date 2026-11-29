---
title: "Why Network Byte Order Is Still Big-Endian"
date: "2026-12-11T10:00:00Z"
categories: ["article", "engineering"]
tags: ["networking", "quic", "http3", "protocols", "wire-format"]
keywords: ["network byte order", "big-endian", "little-endian", "quic endianness", "ietf 97 quic", "gquic q039", "ien 137"]
description: "Most computers today are little-endian, yet almost every network protocol is big-endian. How network byte order became the default, and why QUIC switched back."
slug: "why-network-byte-order-is-still-big-endian"
cover: "cover.svg"
images: ["/posts/why-network-byte-order-is-still-big-endian/cover.svg"]
type: "posts"
devtoSkip: true
canonical_url: https://kmcd.dev/posts/why-network-byte-order-is-still-big-endian/
---

Google managed to deploy a little-endian transport protocol across Chrome and its own servers in the 2010s. Then the IETF got involved, and by 2017, QUIC was big-endian.

I wanted to know why. Almost all of the computers running QUIC were little-endian anyway.

## Big-endian vs. little-endian

For a 32-bit value like `0x12345678`, the two byte orders lay out the same four bytes in opposite order:

{{< diagram >}}
{{< image src="endianness-layout.svg" class="center" inline="true" >}}
{{< /diagram >}}

To convert between the two, a single CPU instruction can reverse all four bytes:

{{< diagram >}}
{{< image src="endianness-swap.svg" class="center" inline="true" >}}
{{< /diagram >}}

In Go 1.27.4 (`GOAMD64=v1`), `binary.LittleEndian.Uint32(b)` and `binary.BigEndian.Uint32(b)` compile to this right after the bounds check:

```asm
; binary.LittleEndian.Uint32(b)
MOVL   (AX), AX

; binary.BigEndian.Uint32(b)
MOVL   (AX), AX
BSWAPL AX
```

That [`bswap`](https://www.felixcloutier.com/x86/bswap) instruction reverses the order of the bytes in the register. With `GOAMD64=v3`, which requires `MOVBE` support, the load and swap become a single `MOVBEL (AX), AX`. On `arm64`, the big-endian load compiles to `MOVWU (R0), R1` followed by [`REVW`](https://developer.arm.com/documentation/ddi0602/latest/Base-Instructions/REV--Byte-reverse-word-) `R1, R0`.

## Network byte order

In the late 1970s, ARPANET connected some very different machines: big-endian IBM mainframes, big-endian [Honeywell 316 IMPs](https://en.wikipedia.org/wiki/Interface_Message_Processor) speaking [BBN Report 1822](https://en.wikipedia.org/wiki/1822_protocol), and DEC PDP-11s that were little-endian for 16-bit values and [middle-endian](https://en.wikipedia.org/wiki/Endianness#Middle-endian) for 32-bit values (which still looks like a prank):

{{< diagram >}}
{{< image src="pdp11-middle-endian.svg" class="center" inline="true" >}}
{{< /diagram >}}

Everyone agreed on the need for a common byte order, and nobody wanted their machine to be the one swapping bytes in software.

The terms themselves come from [IEN 137](https://www.rfc-editor.org/ien/ien137.txt), a memo Danny Cohen published on April Fools' Day in 1980 (*"On Holy Wars and a Plea for Peace"*). In *Gulliver's Travels*, there is a religious dispute over which end of an egg you're supposed to crack open. Cohen thought that was a fitting analogy for the arguments over byte order: both had their advantages, so the internet needed to pick one and move on.

{{< figure src="holy-war-eggs.jpg" width="520px" alt="Editorial cartoon of Big-Endian and Little-Endian Lilliputian engineers arguing over opposite ends of a giant boiled egg" caption="The original holy war over endianness involved eggs." >}}

By 1981, both [IP](https://www.rfc-editor.org/rfc/rfc791.html#appendix-B) (RFC 791) and [TCP](https://www.rfc-editor.org/rfc/rfc793.html) (RFC 793) specified big-endian byte order. Anyone who has ever called `htons()` or `htonl()` has run into this convention; the `"n"` stands for network.

I particularly like the `BUGS` section of the original 1983 4.2BSD [`byteorder(3)`](https://man.freebsd.org/cgi/man.cgi?query=byteorder&sektion=3&manpath=4.2BSD) man page for those functions:

> On the VAX bytes are handled backwards from most everyone else in the world. This is not expected to be fixed in the near future.

IP addresses are also nice to work with in big-endian. Storing IPv4 (4 bytes) or IPv6 (16 bytes) addresses this way lets you sort them lexicographically with `memcmp` and get the same order as comparing them numerically. The bits are also already in the order you'd want for a radix trie.

It makes reading packet captures a little easier too. I much prefer seeing `01 BB` for port 443 over `BB 01`.

Network byte order was also the native byte order on a lot of older server and networking hardware. Think SPARC, Motorola 68k, and the big-endian variants of MIPS and PowerPC.

{{< diagram >}}
{{< image src="osi-endianness.svg" class="center" inline="true" >}}
{{< /diagram >}}

## Little-endian QUIC

Google's hardware in 2016 was quite different: Chrome clients and Google's server fleet were overwhelmingly little-endian x86 and ARM, so Google didn't have much reason to care about big-endian CPUs when developing gQUIC.

In November 2016, the IETF QUIC Working Group met at **IETF 97** to standardize QUIC. Byte order came up right away.

In the [IETF 97 Core Protocol Spec slides](https://datatracker.ietf.org/meeting/97/materials/slides-97-quic-core-protocol-spec-00), Jana Iyengar's slide on endianness had the following bullet points:

> * Q034 uses little-endian numbers, since Chrome runs only on little-endian machines.
> * Also, there are about 21 big-endian machines left in the world.
> * However, IETF uses big-endian for everything.
> * QUIC will interact with HTTP/2 and with TLS, both of which use big-endian.

Later in the same session, Martin Thomson gave a short presentation titled **[QUIC Endian](https://datatracker.ietf.org/meeting/97/materials/slides-97-quic-quic-endian-00.pdf)**. Here's the slide:

{{< figure src="quic-endian-slide.png" alt="Slide 2 from the IETF 97 QUIC endianness presentation: Big ('Every network protocol ever*') vs Little ('Every CPU in existence*')" caption="Martin Thomson's QUIC Endian slide from IETF 97 ([watch the discussion on YouTube](https://youtu.be/u9C4k_Zia54?t=6981))." >}}

Given how contentious byte order was in 1980, I was expecting a much longer discussion. In the [session minutes](https://datatracker.ietf.org/meeting/97/materials/minutes-97-quic-00) (and [on YouTube](https://youtu.be/u9C4k_Zia54?t=6981)), it was over in a couple of minutes. Brian Trammell thought any performance gain was likely zero, and Eric Rescorla noted that variable-length fields needed marshalling anyway. Someone in Jabber asked whether QUIC was supposed to work on big-endian machines or just fail, and the room hummed clearly for big-endian.

## Switching the spec

In December 2016, the working group opened `quicwg/base-drafts` [issue #28](https://github.com/quicwg/base-drafts/issues/28) (*"Switch to big endian"*), followed by a [consensus call](https://mailarchive.ietf.org/arch/browse/quic-issues/?index=mQS6Sjv0RI53WV-MEkog5n5mtGg) on the mailing list.

In [`draft-ietf-quic-transport-00`](https://datatracker.ietf.org/doc/html/draft-ietf-quic-transport-00) (the pre-working-group [`draft-tsvwg-quic-protocol-02`](https://datatracker.ietf.org/doc/html/draft-tsvwg-quic-protocol-02) had similar wording):

> ...all values specified in this document are in little-endian format and all field sizes are in bits.

In January 2017, Martin Thomson landed [commit `b5823a5`](https://github.com/quicwg/base-drafts/commit/b5823a5ce9ec0b165c34854d0bb11acfe5803485) for [`draft-ietf-quic-transport-01`](https://datatracker.ietf.org/doc/html/draft-ietf-quic-transport-01):

> All values specified in this document are in big-endian format and all field sizes are in bits.

Google's own implementation switched to big-endian in April 2017 ([Q039](https://quiche.googlesource.com/quiche/+/refs/heads/interop/rfcv1/quic/core/quic_versions.h)).

[nDPI issue #634](https://github.com/ntop/nDPI/issues/634) shows what happened to passive parsers after Q039. To support both versions of gQUIC, nDPI had to determine the byte order from the protocol version before decoding the remaining fields.

## Was little-endian worth it?

I haven't benchmarked the two versions of QUIC, but looking at the assembly from earlier, I doubt byte order made much of a difference, especially for a protocol that encrypts nearly everything it sends.

With something like [FlatBuffers](https://flatbuffers.dev/internals/) or [Cap'n Proto](https://capnproto.org/encoding.html), there's a good reason to match the CPU's byte order: you may be reading values directly out of the original buffer. With QUIC's variable-length integers, I'd still have some decoding to do even if they were little-endian.

Here's how I'd decode a two-byte varint in [QUIC](https://www.rfc-editor.org/rfc/rfc9000.html#name-variable-length-integer-enc) and [OmniBuf](/posts/variable-length-integers/) (a little-endian binary format I built and benchmarked earlier), assuming the two-byte width is already known:

```go
quic := binary.BigEndian.Uint16(quicBuf) & 0x3fff
omnibuf := binary.LittleEndian.Uint16(omnibufBuf) >> 2
```

Both formats spend two bits in the first wire byte on the integer's length. QUIC puts them in the high bits and OmniBuf puts them in the low bits. Even with OmniBuf's little-endian encoding, I still need to shift the value after loading it. That is essentially the point Eric Rescorla was making at IETF 97.

Imagine parsing a little-endian QUIC packet. The IP and UDP headers are big-endian, the QUIC header is little-endian, and any [TLS 1.3](https://www.rfc-editor.org/rfc/rfc8446.html) handshake messages inside it are big-endian again. That would be annoying.

{{< diagram >}}
{{< image src="quic-stack-endianness.svg" class="center" inline="true" >}}
{{< /diagram >}}

## Stuck with big-endian

There are exceptions to network byte order. [WireGuard](https://www.wireguard.com/protocol/) uses little-endian integers, including the 64-bit packet counter in its transport data messages. Apparently, you can still get away with designing a little-endian network protocol.

After watching the discussion at IETF 97, I would have voted for big-endian too. I think I would have been much more sympathetic to Google's original choice if byte swapping were still expensive.
