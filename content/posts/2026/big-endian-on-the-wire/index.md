---
title: "Why Network Byte Order Is Still Big-Endian"
date: "2026-12-11T10:00:00Z"
categories: ["article", "engineering"]
tags: ["networking", "quic", "http3", "protocols", "wire-format"]
keywords: ["network byte order", "big-endian", "little-endian", "quic endianness", "ietf 97 quic", "gquic q039", "ien 137"]
description: "Most computers today are little-endian, yet almost every network protocol is big-endian. How network byte order became the default, and why QUIC switched back."
slug: "big-endian-on-the-wire"
cover: "cover.svg"
images: ["/posts/big-endian-on-the-wire/cover.svg"]
type: "posts"
devtoSkip: true
canonical_url: https://kmcd.dev/posts/big-endian-on-the-wire/
draft: true
---

I briefly mentioned network byte order in my post on [variable-length integers](/posts/variable-length-integers/). It's a bit strange that most of the computers we use today are little-endian, yet the protocols they use to talk to each other are mostly big-endian.

Google's original implementation of QUIC was little-endian. It stayed that way until the IETF got involved. By 2017, even Google's own implementation had switched to big-endian.

## Big vs. little-endian

For a 32-bit value like `0x12345678`, the two formats lay out the same four bytes in opposite order:

{{< diagram >}}
{{< image src="endianness-layout.svg" class="center" inline="true" >}}
{{< /diagram >}}

Converting between the two takes very little machine code on modern hardware. On x86 there's [`bswap`](https://www.felixcloutier.com/x86/bswap) (plus `movbe` on newer chips, which combines the load and byte swap), and on ARM there's [`rev`](https://developer.arm.com/documentation/ddi0602/latest/Base-Instructions/REV--Byte-reverse-word-).

{{< diagram >}}
{{< image src="endianness-swap.svg" class="center" inline="true" >}}
{{< /diagram >}}

With Go 1.27.4 on `amd64`, compiling `binary.LittleEndian.Uint32(b)` vs. `binary.BigEndian.Uint32(b)` produces this right after the slice bounds check:

```asm
; binary.LittleEndian.Uint32(b)
MOVL   (AX), AX

; binary.BigEndian.Uint32(b)
MOVL   (AX), AX
BSWAPL AX
```

On `arm64`, the big-endian load compiles to `MOVWU (R0), R1` followed by `REVW R1, R0`.

## Network byte order

In the late 1970s, ARPANET connected some very different machines: big-endian IBM mainframes, big-endian [Honeywell 316 IMPs](https://en.wikipedia.org/wiki/Interface_Message_Processor) speaking [BBN Report 1822](https://en.wikipedia.org/wiki/1822_protocol), and DEC PDP-11s that were little-endian for 16-bit values and [middle-endian](https://en.wikipedia.org/wiki/Endianness#Middle-endian) for 32-bit values (which still looks like a prank):

{{< diagram >}}
{{< image src="pdp11-middle-endian.svg" class="center" inline="true" >}}
{{< /diagram >}}

Everyone agreed on the need for a common byte order, and nobody wanted their machine to be the one swapping bytes in software.

The terms themselves come from [IEN 137](https://www.rfc-editor.org/ien/ien137.txt), a memo Danny Cohen published on April Fools' Day in 1980 (*"On Holy Wars and a Plea for Peace"*). In *Gulliver's Travels*, there is a religious dispute over which end of an egg you're supposed to crack open. Cohen thought that was a fitting analogy for the arguments over byte order: both had their advantages, so the internet needed to pick one and move on.

{{< figure src="holy-war-eggs.jpg" width="520px" alt="Editorial cartoon of Big-Endian and Little-Endian Lilliputian engineers arguing over opposite ends of a giant boiled egg" caption="The original holy war over endianness involved eggs." >}}

By 1981, both [IP](https://www.rfc-editor.org/rfc/rfc791.html#appendix-B) (RFC 791) and [TCP](https://www.rfc-editor.org/rfc/rfc793.html) (RFC 793) specified big-endian byte order. Anyone who has ever called `htons()` or `htonl()` has run into this convention; the `"n"` stands for network byte order.

I particularly like the `BUGS` section of the original 1983 4.2BSD [`byteorder(3)`](https://man.freebsd.org/cgi/man.cgi?query=byteorder&sektion=3&manpath=4.2BSD) man page for those functions:

> On the VAX bytes are handled backwards from most everyone else in the world. This is not expected to be fixed in the near future.

IP addresses are also nice to work with in big-endian. Storing IPv4 addresses as four bytes lets you sort them lexicographically with `memcmp` and get the same result as sorting `uint32`s. The bits are also already in the order you'd want for a radix trie.

It makes reading packet captures a little easier too. I much prefer seeing `01 BB` for port 443 over `BB 01`.

Network byte order was also the native byte order on a lot of older server and networking hardware. Think SPARC, Motorola 68k, and the big-endian variants of MIPS and PowerPC.

{{< diagram >}}
{{< image src="osi-endianness.svg" class="center" inline="true" >}}
{{< /diagram >}}

Google's infrastructure in the 2010s looked quite a bit different.

## Little-endian QUIC

Google didn't have much reason to care about big-endian CPUs when developing gQUIC.

In November 2016, the IETF QUIC Working Group met at **IETF 97** to standardize QUIC. Byte order came up right away.

In the [IETF 97 Core Protocol Spec slides](https://datatracker.ietf.org/meeting/97/materials/slides-97-quic-core-protocol-spec-00), Jana Iyengar had this slide under *Endian-ness*:

> * Q034 uses little-endian numbers, since Chrome runs only on little-endian machines.
> * Also, there are about 21 big-endian machines left in the world.
> * However, IETF uses big-endian for everything.
> * QUIC will interact with HTTP/2 and with TLS, both of which use big-endian.

Later in the same session, Martin Thomson gave a short presentation titled **[QUIC Endian](https://datatracker.ietf.org/meeting/97/materials/slides-97-quic-quic-endian-00.pdf)**. Here's the slide:

{{< figure src="quic-endian-slide.png" alt="Slide 2 from the IETF 97 QUIC endianness presentation: Big ('Every network protocol ever*') vs Little ('Every CPU in existence*')" caption="Martin Thomson's QUIC Endian slide from IETF 97 ([watch the discussion on YouTube](https://youtu.be/u9C4k_Zia54?t=6981))." >}}

Given how contentious byte order was in 1980, I was expecting a much longer discussion. In the [session minutes](https://datatracker.ietf.org/meeting/97/materials/minutes-97-quic-00) (and [on YouTube](https://youtu.be/u9C4k_Zia54?t=6981)), it was over in a couple of minutes: Brian Trammell thought any performance gain was likely zero, Eric Rescorla noted that variable-length fields needed marshalling anyway, someone in Jabber asked whether QUIC was supposed to work on big-endian machines or just fail, and the room hummed clearly for big-endian.

## Switching the spec

In December 2016, the working group opened `quicwg/base-drafts` [issue #28](https://github.com/quicwg/base-drafts/issues/28) (*"Switch to big endian"*), followed by a [consensus call](https://mailarchive.ietf.org/arch/browse/quic-issues/?index=mQS6Sjv0RI53WV-MEkog5n5mtGg) on the mailing list.

In [`draft-ietf-quic-transport-00`](https://datatracker.ietf.org/doc/html/draft-ietf-quic-transport-00) (the pre-working-group [`draft-tsvwg-quic-protocol-02`](https://datatracker.ietf.org/doc/html/draft-tsvwg-quic-protocol-02) had similar wording):

> ...all values specified in this document are in little-endian format and all field sizes are in bits.

In January 2017, Martin Thomson landed [commit `b5823a5`](https://github.com/quicwg/base-drafts/commit/b5823a5ce9ec0b165c34854d0bb11acfe5803485) for [`draft-ietf-quic-transport-01`](https://datatracker.ietf.org/doc/html/draft-ietf-quic-transport-01):

> All values specified in this document are in big-endian format and all field sizes are in bits.

Google's own implementation switched to big-endian in April 2017 ([Q039](https://quiche.googlesource.com/quiche/+/refs/heads/interop/rfcv1/quic/core/quic_versions.h)).

This was a bit of a problem for anyone trying to parse QUIC traffic. [nDPI issue #634](https://github.com/ntop/nDPI/issues/634) is a good example: the parser now had to check which version of QUIC it was looking at before it knew how to read the integers.

## Was it worth it?

How much performance were we actually leaving on the table by sticking with big-endian? On x86, we're mostly talking about a `BSWAPL` instruction. How much CPU time are we really spending on byte swaps compared to encryption?

With something like [FlatBuffers](https://flatbuffers.dev/internals/) or [Cap'n Proto](https://capnproto.org/encoding.html), there's a good reason to match the CPU's byte order: you may be reading values directly out of the original buffer. I don't see much room for that in QUIC, given its variable-width and unaligned fields.

Here's [RFC 9000](https://www.rfc-editor.org/rfc/rfc9000.html#name-variable-length-integer-enc)'s two-byte QUIC varint compared to [OmniBuf](/posts/variable-length-integers/)'s (assuming the two-byte width is already known):

```go
quic := binary.BigEndian.Uint16(quicBuf) & 0x3fff
omnibuf := binary.LittleEndian.Uint16(omnibufBuf) >> 2
```

Both formats spend two bits on the length of the integer. QUIC puts them in the high bits and OmniBuf puts them in the low bits.

Imagine parsing a little-endian QUIC packet. The IP and UDP headers are big-endian, the QUIC header is little-endian, and any [TLS 1.3](https://www.rfc-editor.org/rfc/rfc8446.html) handshake messages inside it are big-endian again. That would be annoying.

{{< diagram >}}
{{< image src="quic-stack-endianness.svg" class="center" inline="true" >}}
{{< /diagram >}}

## No win scenario

I wish QUIC had stayed little-endian, mostly because I'm curious whether anything else would have followed. Google had already deployed it at enormous scale and still ended up changing the byte order.

I'm tempted to dig up the old gQUIC implementation and benchmark the change. My guess is that I'd have a hard time measuring the difference.
