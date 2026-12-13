---
title: "Why Network Byte Order Is Still Big-Endian"
date: "2026-12-13T10:00:00Z"
categories: ["article", "engineering"]
tags: ["networking", "quic", "http3", "protocols", "wire-format"]
keywords: ["network byte order", "big-endian", "little-endian", "quic endianness", "ietf 97 quic", "gquic q039", "ien 137"]
description: "Most computers today are little-endian, yet almost every network protocol is big-endian. How network byte order became the default, and why QUIC switched back."
slug: "why-network-byte-order-is-still-big-endian"
cover: "cover.svg"
images: ["/posts/why-network-byte-order-is-still-big-endian/cover.svg"]
type: "posts"
draft: true
devtoSkip: true
canonical_url: https://kmcd.dev/posts/why-network-byte-order-is-still-big-endian/
---

Nearly every CPU you touch today is little-endian: x86 laptops and servers, Apple Silicon Macs, and ARM phones. Yet almost every packet leaving those machines writes its multi-byte integers in big-endian, better known as **network byte order**.

For a few years in the 2010s, Google broke that rule at massive scale. Because Google controlled both Chrome and its own server fleet, its original version of QUIC (now usually called gQUIC) encoded integers in little-endian to match the hardware at both ends. At its peak, a huge slice of Chrome traffic to Google Search and YouTube ran over a little-endian transport protocol.

Then Google brought QUIC to the IETF for standardization. Within two months of the working group's first meeting, QUIC was big-endian again, and Google soon flipped its own production traffic to match.

While writing my recent post on [variable-length integers](/posts/variable-length-integers/), I ran across the IETF slide deck where that decision happened and wanted to pull on the thread. How did big-endian become the law of the internet in the first place, and why did Google give up little-endian QUIC without much of a fight?

## Big-endian vs. little-endian

Before getting into the history, it helps to see what swapping byte order actually costs a modern CPU.

Take a 32-bit integer like `0x12345678`. Both byte orders store the exact same four bytes in memory, just starting from opposite ends. Big-endian puts the most significant byte (`0x12`) at the lowest memory address, while little-endian puts the least significant byte (`0x78`) first:

{{< diagram >}}
{{< image src="endianness-layout.svg" class="center" inline="true" >}}
{{< /diagram >}}

Converting between the two just reverses the order of those four bytes:

{{< diagram >}}
{{< image src="endianness-swap.svg" class="center" inline="true" >}}
{{< /diagram >}}

On early minicomputers and microprocessors, reversing four bytes meant shifting, masking, and OR-ing them together in software. On modern processors, it takes a single instruction. In Go 1.27.4 (`GOAMD64=v1`), `binary.LittleEndian.Uint32(b)` and `binary.BigEndian.Uint32(b)` compile to this right after the slice bounds check:

```asm
; binary.LittleEndian.Uint32(b)
MOVL   (AX), AX

; binary.BigEndian.Uint32(b)
MOVL   (AX), AX
BSWAPL AX
```

That [`bswap`](https://www.felixcloutier.com/x86/bswap) instruction reverses the bytes in the register in place. If you compile with `GOAMD64=v3`, which assumes `MOVBE` support, the load and byte swap fold into a single `MOVBEL (AX), AX` instruction. On `arm64`, a 32-bit big-endian read compiles to `MOVWU (R0), R1` followed by [`REVW`](https://developer.arm.com/documentation/ddi0602/latest/Base-Instructions/REV--Byte-reverse-word-) `R1, R0`.

Flipping byte order today is practically free. That was not true when engineers first had to pick a standard for the internet.

## Network byte order

In the late 1970s, ARPANET wasn't connecting a monoculture of x86 machines. It stitched together hardware that couldn't even agree on word sizes, let alone byte order: big-endian IBM mainframes, 16-bit big-endian [Honeywell 316 IMPs](https://en.wikipedia.org/wiki/Interface_Message_Processor) (the packet switches running the ARPANET backbone over [BBN Report 1822](https://en.wikipedia.org/wiki/1822_protocol)), 36-bit PDP-10s, and DEC PDP-11s. The PDP-11 was little-endian within each 16-bit word, but stored 32-bit values with the high 16-bit word first, producing a [middle-endian](https://en.wikipedia.org/wiki/Endianness#Middle-endian) layout that still looks like a prank:

{{< diagram >}}
{{< image src="pdp11-middle-endian.svg" class="center" inline="true" >}}
{{< /diagram >}}

Everyone agreed that network headers needed a single canonical byte order, and nobody wanted their machine to be the one burning CPU cycles rearranging bytes in software on every packet.

By 1980, the argument was holding up protocol design. On April Fools' Day 1980, Danny Cohen published [IEN 137](https://www.rfc-editor.org/ien/ien137.txt) (*"On Holy Wars and a Plea for Peace"*), the memo that introduced the terms "big-endian" and "little-endian" to computing. Cohen borrowed them from *Gulliver's Travels*, where two factions fight a bloody religious war over which end of a boiled egg you are supposed to crack open. His point was that either byte order worked fine if applied consistently; the real mess came from mixing them, so engineers needed to pick one and move on.

{{< figure src="holy-war-eggs.jpg" width="520px" alt="Editorial cartoon of Big-Endian and Little-Endian Lilliputian engineers arguing over opposite ends of a giant boiled egg" caption="The original holy war over endianness involved eggs." >}}

Peace landed on the big-endian side. When Jon Postel published [IP](https://www.rfc-editor.org/rfc/rfc791.html#appendix-B) (RFC 791) and [TCP](https://www.rfc-editor.org/rfc/rfc793.html) (RFC 793) in September 1981, both specs mandated big-endian byte order on the wire.

At the time, big-endian wasn't a contrarian choice. Alongside IBM mainframes and the ARPANET IMPs, many of the Unix workstations and routers that built out the early internet ran on big-endian CPUs, including Motorola 68k, SPARC, and the big-endian variants of MIPS and PowerPC. When 4.2BSD introduced `htons()` and `htonl()` in 1983 to convert between **h**ost and **n**etwork order, little-endian machines like DEC's VAX were treated as the odd ones out. You can hear that attitude in the `BUGS` section of the original 4.2BSD [`byteorder(3)`](https://man.freebsd.org/cgi/man.cgi?query=byteorder&sektion=3&manpath=4.2BSD) man page:

> On the VAX bytes are handled backwards from most everyone else in the world. This is not expected to be fixed in the near future.

The "backwards" camp eventually won the CPU market completely, first through Intel's x86 line and later through little-endian ARM. Even so, big-endian turned out to have real ergonomic perks on the wire:

* **Prefix routing and sorting:** IPv4 (4 bytes) and IPv6 (16 bytes) addresses put the network prefix in the most significant bits. Storing them in big-endian means `memcmp` sorts IP addresses in numerical order, and longest-prefix lookups in a radix trie can walk the bytes straight from left to right.
* **Readable hex dumps:** Big-endian bytes in Wireshark or `tcpdump` read in the same left-to-right order we write hexadecimal numbers. Seeing `01 BB` for port 443 (`0x01BB`) requires a lot less mental gymnastics than `BB 01`.

As new protocols stacked on top of Ethernet and IP over the decades, from UDP and DNS to TLS and HTTP/2, every layer kept big-endian on the wire even as little-endian CPUs took over the machines at either end:

{{< diagram >}}
{{< image src="osi-endianness.svg" class="center" inline="true" >}}
{{< /diagram >}}

## Little-endian QUIC

When Google started developing QUIC around 2012, it wasn't writing a spec in an IETF working group. It was running a fast-moving experiment where Google controlled both endpoints: Chrome on the client and Google's servers on the backend.

In that world, network byte order looked like pure historical inertia. Almost every device running Chrome and every server in Google's fleet was little-endian x86 or ARM, so early gQUIC documents explicitly specified little-endian integers instead of network byte order. By 2016, Google had proved the protocol worked at planetary scale.

Standardizing QUIC changed the constraints. Turning gQUIC into an internet standard meant opening up the wire format to independent implementations, replacing Google's custom `QUIC Crypto` handshake with TLS 1.3, and rethinking every shortcut Google had taken while controlling both ends of the wire.

In November 2016, the newly chartered IETF QUIC Working Group held its first formal meeting at **IETF 97** in Seoul. Endianness came up right away. Presenting the [Core Protocol Spec overview](https://datatracker.ietf.org/meeting/97/materials/slides-97-quic-core-protocol-spec-00) (based on gQUIC `Q034`), Google's Jana Iyengar summed up the situation in four bullets:

> * Q034 uses little-endian numbers, since Chrome runs only on little-endian machines.
> * Also, there are about 21 big-endian machines left in the world.
> * However, IETF uses big-endian for everything.
> * QUIC will interact with HTTP/2 and with TLS, both of which use big-endian.

Later in the same session, Mozilla's Martin Thomson gave a two-slide presentation titled **[QUIC Endian](https://datatracker.ietf.org/meeting/97/materials/slides-97-quic-quic-endian-00.pdf)** that boiled 36 years of hardware and protocol history down to a single slide:

{{< figure src="quic-endian-slide.png" alt="Slide 2 from the IETF 97 QUIC endianness presentation: Big ('Every network protocol ever*') vs Little ('Every CPU in existence*')" caption="Martin Thomson's QUIC Endian slide from IETF 97 ([watch the discussion on YouTube](https://youtu.be/u9C4k_Zia54?t=6981))." >}}

Given how contentious byte order was in 1980, I expected a long fight when I pulled up the [session minutes](https://datatracker.ietf.org/meeting/97/materials/minutes-97-quic-00) and the [recording on YouTube](https://www.youtube.com/watch?v=u9C4k_Zia54&t=6981s). Instead, the whole discussion wrapped up in a couple of minutes.

Nobody at the microphone tried to defend little-endian on performance grounds. Brian Trammell noted that any CPU savings on modern hardware were likely zero. Eric Rescorla (editor of TLS 1.3) pointed out that because QUIC uses unaligned, variable-length fields rather than fixed C structs you can map straight onto memory, parsers already have to marshal bytes manually anyway. Someone in the Jabber chat dryly asked whether QUIC was expected to work on big-endian machines or just fail, the chairs called for a hum, and the room hummed decisively for big-endian.

## Switching the spec

Changing the IETF draft was easy because nobody had deployed IETF QUIC in production yet. In December 2016, the working group opened `quicwg/base-drafts` [issue #28](https://github.com/quicwg/base-drafts/issues/28) (*"Switch to big endian"*) and confirmed the decision with a [consensus call](https://mailarchive.ietf.org/arch/browse/quic-issues/?index=mQS6Sjv0RI53WV-MEkog5n5mtGg) on the mailing list. [`draft-ietf-quic-transport-00`](https://datatracker.ietf.org/doc/html/draft-ietf-quic-transport-00) (like the pre-working-group [`draft-tsvwg-quic-protocol-02`](https://datatracker.ietf.org/doc/html/draft-tsvwg-quic-protocol-02)) had specified that *"all values specified in this document are in little-endian format"*. In January 2017, Martin Thomson landed [commit `b5823a5`](https://github.com/quicwg/base-drafts/commit/b5823a5ce9ec0b165c34854d0bb11acfe5803485) for [`draft-ietf-quic-transport-01`](https://datatracker.ietf.org/doc/html/draft-ietf-quic-transport-01), flipping that rule to big-endian.

What surprised me more is that Google didn't wait for RFC 9000 (which shipped in 2021) to flip its own production traffic. Google's rollout strategy was to evolve live gQUIC incrementally toward the IETF design one version at a time, using Chrome and Google's servers as a testbed. In April 2017, gQUIC version **[Q039](https://quiche.googlesource.com/quiche/+/refs/heads/interop/rfcv1/quic/core/quic_versions.h)** switched gQUIC's transport integers from little-endian to big-endian.

For Chrome and Google's servers, that cutover was clean: gQUIC packets carried a four-byte ASCII version tag (`Q034`, `Q039`, and so on) in the header, so both sides agreed on a version before interpreting multi-byte fields. For passive packet analyzers and firewalls trying to inspect traffic in flight, it was a headache.

In [Wireshark's gQUIC dissector](https://github.com/wireshark/wireshark/blob/master/epan/dissectors/packet-gquic.c), the parser had to inspect the version number first and toggle an encoding flag between `ENC_LITTLE_ENDIAN` (before `Q039`) and `ENC_BIG_ENDIAN` (`Q039` and later) before reading packet numbers, stream IDs, or lengths. To make things messier, `Q039` only flipped the transport framing; tags and offsets inside gQUIC's legacy `CHLO` crypto handshake stayed little-endian until Google later moved to TLS 1.3. You can see the fallout in deep-packet inspection tools like nDPI ([nDPI issue #634](https://github.com/ntop/nDPI/issues/634)), where `Q039` broke YouTube and Gmail detection and exposed naive pointer casts when someone ran the parser on a big-endian `mips64` machine.

## Was little-endian worth it?

There are serialization formats where matching the CPU's native byte order genuinely pays off. Tools like [FlatBuffers](https://flatbuffers.dev/internals/) and [Cap'n Proto](https://capnproto.org/encoding.html) align fixed-width fields carefully in memory so a program on a little-endian host can read numbers directly out of the input buffer with zero parsing or copying. Having to byte-swap every field access there would defeat the point.

QUIC never worked like that. To keep packet headers and frames compact, [RFC 9000](https://www.rfc-editor.org/rfc/rfc9000.html#name-variable-length-integer-enc) packs unaligned, variable-length integers back-to-back. The top two bits of the first byte tell you whether the integer is 1, 2, 4, or 8 bytes wide, and the remaining bits hold the big-endian value.

Compare decoding a two-byte varint in QUIC against [OmniBuf](/posts/variable-length-integers/), a little-endian binary format I built recently where the length tag lives in the low bits, assuming we already branched on the two-byte width:

```go
quic := binary.BigEndian.Uint16(quicBuf) & 0x3fff
omnibuf := binary.LittleEndian.Uint16(omnibufBuf) >> 2
```

Both decoders have to check the prefix bits to determine the width, load two unaligned bytes into a register, and strip off the two tag bits (masking the top bits in QUIC, shifting off the bottom bits in OmniBuf). That is Eric Rescorla's point from IETF 97 in two lines of Go. Once you are already branching on variable widths and shifting or masking values in registers, a single `BSWAP` (or a `MOVBE` load) barely registers. When I [benchmarked six varint encodings in Go](/posts/variable-length-integers/), decode throughput was dominated by branch prediction on mixed integer widths and data dependencies finding the next offset, not byte order.

Zoom out to a full QUIC implementation and integer endianness matters even less. Every QUIC packet goes through UDP socket I/O, header protection removal, and AEAD decryption (AES-GCM or ChaCha20-Poly1305). Saving a register byte-swap on a frame header after running authenticated encryption over the payload isn't going to show up in a CPU profile.

Keeping QUIC little-endian, on the other hand, would have baked an awkward layer sandwich into the middle of the web stack. Inside a single packet, a parser or human reading a hex dump would go from big-endian IP and UDP headers, into a little-endian QUIC header and `CRYPTO` frame, and right back into big-endian [TLS 1.3](https://www.rfc-editor.org/rfc/rfc8446.html) handshake messages inside that frame:

{{< diagram >}}
{{< image src="quic-stack-endianness.svg" class="center" inline="true" >}}
{{< /diagram >}}

## Stuck with big-endian

You can still get away with shipping a little-endian network protocol if you design a self-contained stack outside the IETF. [WireGuard](https://www.wireguard.com/protocol/) uses little-endian fields in its fixed-layout headers, including the 64-bit packet counter in its transport data messages (which feeds straight into ChaCha20-Poly1305's little-endian nonce), and it doesn't have to carry TLS 1.3 frames inside it.

QUIC had to live inside forty years of existing internet conventions and tooling. If byte swapping still required a software loop on every field like it did in 1980, Google's little-endian rebellion might have stuck. Instead, CPUs got fast enough at flipping bytes that consistency across the stack won in a couple of minutes. After watching the discussion at IETF 97, I would have hummed for big-endian too.
