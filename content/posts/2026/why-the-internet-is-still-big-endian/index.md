---
title: "Why the Internet Is Still Big-Endian"
date: "2026-12-13T10:00:00Z"
categories: ["article", "engineering"]
tags: ["networking", "quic", "http3", "protocols", "wire-format"]
keywords: ["network byte order", "big-endian", "little-endian", "quic endianness", "ietf 97 quic", "gquic q039", "ien 137"]
description: "Most computers today are little-endian, yet almost every network protocol is big-endian. How network byte order became the default, and why QUIC switched back."
slug: "why-the-internet-is-still-big-endian"
cover: "cover.svg"
images: ["/posts/why-the-internet-is-still-big-endian/cover.svg"]
type: "posts"
draft: true
devtoSkip: true
canonical_url: https://kmcd.dev/posts/why-the-internet-is-still-big-endian/
---

x86 is little-endian, and so is RISC-V. ARM silicon can technically run either way, though every phone, laptop, and cloud server you touch runs it little-endian. Still, every time two of those machines talk over IP, the sender flips multi-byte header fields into big-endian ("network byte order") and the receiver flips them right back.

Google tried to stop doing this. Early versions of QUIC wrote integers onto the wire in little-endian and carried a large share of Chrome, Search, and YouTube traffic that way for years. When Google brought QUIC to the IETF for standardization (where it became RFC 9000, the transport underneath HTTP/3), one of the working group's first decisions was to switch the whole protocol back to big-endian.

## What swapping bytes costs

Take a 32-bit integer like `0x12345678`. Big-endian stores the most significant byte (`0x12`) at byte 0, the lowest memory address. Little-endian puts the least significant byte (`0x78`) at byte 0 instead:

{{< diagram >}}
{{< image src="endianness-layout.svg" class="center" inline="true" >}}
{{< /diagram >}}

Converting between them reverses those four bytes:

{{< diagram >}}
{{< image src="endianness-swap.svg" class="center" inline="true" >}}
{{< /diagram >}}

On 1970s minicomputers and early microprocessors, reversing a 32-bit integer in software meant chaining together bit shifts, masks, and bitwise ORs. Modern CPUs do it in hardware. In Go 1.27.4 (`GOAMD64=v1`), right past the slice bounds check, `binary.LittleEndian.Uint32(b)` and `binary.BigEndian.Uint32(b)` compile to:

```asm
; binary.LittleEndian.Uint32(b)
MOVL   (AX), AX

; binary.BigEndian.Uint32(b)
MOVL   (AX), AX
BSWAPL AX
```

[`bswap`](https://www.felixcloutier.com/x86/bswap) reverses the four bytes in place inside `AX`. Build with `GOAMD64=v3` (enabling `MOVBE`) and the load and swap collapse into a single `MOVBEL (AX), AX`. On `arm64`, a 32-bit big-endian read emits `MOVWU (R0), R1` and [`REVW`](https://developer.arm.com/documentation/ddi0602/latest/Base-Instructions/REV--Byte-reverse-word-) `R1, R0`.

## ARPANET and the "backwards" VAX

Late-1970s ARPANET tied together machines that couldn't even agree on word size, let alone byte order: big-endian IBM mainframes, 36-bit PDP-10s, 16-bit big-endian [Honeywell 316 IMPs](https://en.wikipedia.org/wiki/Interface_Message_Processor) (the packet switches running the backbone over [BBN Report 1822](https://en.wikipedia.org/wiki/1822_protocol)), and DEC PDP-11s. The PDP-11 didn't fit cleanly into either camp. It was little-endian within each 16-bit word, yet stored 32-bit values with the upper 16-bit word first, giving it a [middle-endian](https://en.wikipedia.org/wiki/Endianness#Middle-endian) layout:

{{< diagram >}}
{{< image src="pdp11-middle-endian.svg" class="center" inline="true" >}}
{{< /diagram >}}

Packet headers needed a single wire order, and because software byte-swapping burned real cycles back then, nobody wanted their hardware stuck doing the conversion on every packet.

Danny Cohen gave the argument its modern names on April 1, 1980 in [IEN 137](https://www.rfc-editor.org/ien/ien137.txt), *"On Holy Wars and a Plea for Peace"*. He borrowed "big-endian" and "little-endian" from *Gulliver's Travels*, where two factions go to war over which end of a boiled egg to crack. Cohen wasn't arguing that one side was inherently right; either byte order worked fine so long as everyone picked one and stopped mixing them.

{{< figure src="holy-war-eggs.jpg" width="520px" alt="Editorial cartoon of Big-Endian and Little-Endian Lilliputian engineers arguing over opposite ends of a giant boiled egg" caption="The original holy war over endianness involved eggs." >}}

Jon Postel made the call for the internet in September 1981 when [IP](https://www.rfc-editor.org/rfc/rfc791.html#appendix-B) (RFC 791) and [TCP](https://www.rfc-editor.org/rfc/rfc793.html) (RFC 793) both specified big-endian headers. In 1981, big-endian looked like the mainstream choice. Alongside IBM mainframes and the ARPANET IMPs, much of the Unix workstation and router hardware built over the next decade ran on big-endian chips: Motorola 68k, SPARC, PowerPC, and big-endian MIPS. When 4.2BSD added `htons()` and `htonl()` in 1983 to convert between host and network order, DEC's little-endian VAX was treated as the oddball. From the `BUGS` section of the 4.2BSD [`byteorder(3)`](https://man.freebsd.org/cgi/man.cgi?query=byteorder&sektion=3&manpath=4.2BSD) man page:

> On the VAX bytes are handled backwards from most everyone else in the world. This is not expected to be fixed in the near future.

x86 and later ARM took over the CPU market anyway, though big-endian stayed convenient on the wire. Because IPv4 and IPv6 put the network prefix in the most significant bits, `memcmp` sorts big-endian IP addresses numerically and radix-trie route lookups can scan bytes straight from left to right. Hex dumps are easier to read by eye, too: port 443 (`0x01BB`) shows up in Wireshark or `tcpdump` as `01 BB` rather than `BB 01`.

Newer protocols stacked on top of IP kept the same convention through UDP, DNS, TLS, and HTTP/2. Little-endian mostly showed up down at the link layer (802.11 Wi-Fi frames, for instance) or inside specific application payloads:

{{< diagram >}}
{{< image src="osi-endianness.svg" class="center" inline="true" >}}
{{< /diagram >}}

## gQUIC and IETF 97

When Google started building QUIC around 2012, Google controlled both ends of the socket: Chrome on the client, Google's servers at the edge. Every client device and backend machine in that fleet ran little-endian x86 or ARM, so gQUIC dropped network byte order and wrote multi-byte integers in little-endian. By 2016, huge volumes of production Google traffic ran over it.

Bringing QUIC to the IETF opened those early choices back up. Independent stacks now had to interoperate from a spec, and Google's custom `QUIC Crypto` handshake was being replaced by TLS 1.3.

Endianness came up at the working group's first formal meeting at IETF 97 in Seoul (November 2016). Presenting the [Core Protocol Spec overview](https://datatracker.ietf.org/meeting/97/materials/slides-97-quic-core-protocol-spec-00) (based on gQUIC `Q034`), Google's Jana Iyengar laid out the situation in four bullets:

> * Q034 uses little-endian numbers, since Chrome runs only on little-endian machines.
> * Also, there are about 21 big-endian machines left in the world.
> * However, IETF uses big-endian for everything.
> * QUIC will interact with HTTP/2 and with TLS, both of which use big-endian.

Later in the same session, Mozilla's Martin Thomson put up a two-slide presentation titled *[QUIC Endian](https://datatracker.ietf.org/meeting/97/materials/slides-97-quic-quic-endian-00.pdf)*. Slide two put the whole trade-off on one screen:

{{< figure src="quic-endian-slide.png" alt="Slide 2 from the IETF 97 QUIC endianness presentation: Big ('Every network protocol ever*') vs Little ('Every CPU in existence*')" caption="Martin Thomson's QUIC Endian slide from IETF 97 ([watch the discussion on YouTube](https://youtu.be/u9C4k_Zia54?t=6981))." >}}

Reading the [session minutes](https://datatracker.ietf.org/meeting/97/materials/minutes-97-quic-00) and watching the [YouTube recording](https://www.youtube.com/watch?v=u9C4k_Zia54&t=6981s), I half-expected a replay of the 1980 arguments. Instead, the mic line lasted about two minutes.

Nobody argued that little-endian would make QUIC faster. Brian Trammell said the CPU savings on current hardware were probably zero. Eric Rescorla (the editor of TLS 1.3) pointed out that QUIC headers aren't fixed, aligned C structs you can cast directly over a packet buffer; fields are unaligned and variable-length, so parsers have to shift and assemble bytes by hand regardless. Someone in the Jabber chat asked jokingly whether QUIC was supposed to work on big-endian machines or just fail. The chairs called for a hum, got a loud one for big-endian, and moved on to the next topic.

## Flipping live traffic in Q039

Changing the IETF draft took very little ceremony because nobody had deployed IETF QUIC yet. The working group logged `quicwg/base-drafts` [issue #28](https://github.com/quicwg/base-drafts/issues/28) (*"Switch to big endian"*), confirmed it with a mailing-list [consensus call](https://mailarchive.ietf.org/arch/browse/quic-issues/?index=mQS6Sjv0RI53WV-MEkog5n5mtGg) in December 2016, and merged Martin Thomson's [commit `b5823a5`](https://github.com/quicwg/base-drafts/commit/b5823a5ce9ec0b165c34854d0bb11acfe5803485) in January 2017. Where [`draft-ietf-quic-transport-00`](https://datatracker.ietf.org/doc/html/draft-ietf-quic-transport-00) (and the earlier [`draft-tsvwg-quic-protocol-02`](https://datatracker.ietf.org/doc/html/draft-tsvwg-quic-protocol-02)) had stated that *"all values specified in this document are in little-endian format"*, [`draft-ietf-quic-transport-01`](https://datatracker.ietf.org/doc/html/draft-ietf-quic-transport-01) switched everything to big-endian.

Google didn't wait until RFC 9000 shipped in 2021 to change its live traffic, either. Chrome and Google's servers migrated production gQUIC toward the IETF design one version number at a time. In April 2017, gQUIC [`Q039`](https://quiche.googlesource.com/quiche/+/refs/heads/interop/rfcv1/quic/core/quic_versions.h) flipped transport integers from little-endian to big-endian.

For Google's own endpoints, that rollout was straightforward: every gQUIC packet carried a four-byte ASCII version tag (`Q034`, `Q039`, and so on) near the start of the header, telling the parser which byte order to expect before reading further. Packet sniffers and firewalls sitting in the middle of the path had a much messier job.

[Wireshark's gQUIC dissector](https://github.com/wireshark/wireshark/blob/master/epan/dissectors/packet-gquic.c) had to read the version tag first and set an encoding flag to either `ENC_LITTLE_ENDIAN` (before `Q039`) or `ENC_BIG_ENDIAN` (`Q039` and later) before decoding packet numbers, lengths, or stream IDs. And `Q039` only converted the transport framing: tags and offsets inside gQUIC's legacy `CHLO` crypto handshake stayed little-endian until Google swapped the handshake over to TLS 1.3. Over in nDPI ([nDPI issue #634](https://github.com/ntop/nDPI/issues/634)), `Q039` broke YouTube and Gmail traffic detection and exposed broken pointer casts when someone tested the parser on a big-endian `mips64` host.

## Why little-endian wouldn't have made QUIC faster

Native little-endian wire formats pay off when they avoid parsing altogether. [FlatBuffers](https://flatbuffers.dev/internals/) and [Cap'n Proto](https://capnproto.org/encoding.html) pad and align fixed-width fields in memory so a little-endian CPU can read integers straight out of a receive buffer with no decode or copy step. Putting a byte-swap on every field access there would wreck their main selling point.

QUIC's wire format looks nothing like that. Even early gQUIC packed unaligned, variable-width integers (1-to-6-byte packet numbers, variable-length stream IDs and offsets) signaled by header flag bits. Finalized IETF QUIC ([RFC 9000](https://www.rfc-editor.org/rfc/rfc9000.html#name-variable-length-integer-enc)) uses variable-length integers where the top two bits of the first byte pick a length of 1, 2, 4, or 8 bytes and the remaining bits carry the big-endian value.

Compare the two-byte varint decode in QUIC with [OmniBuf](/posts/variable-length-integers/), a little-endian format I built that puts the length tag in the low bits (assuming we've already checked the tag and branched to the two-byte width):

```go
quic := binary.BigEndian.Uint16(quicBuf) & 0x3fff
omnibuf := binary.LittleEndian.Uint16(omnibufBuf) >> 2
```

Both decoders inspect tag bits to find the width, load two unaligned bytes into a register, and strip the two tag bits (masking the top bits for QUIC, shifting off the low bits for OmniBuf). Once you're already branching on variable widths and masking or shifting in registers, as Rescorla noted at IETF 97, a `BSWAP` or `MOVBE` costs next to nothing. When I [benchmarked six varint encodings in Go](/posts/variable-length-integers/), decode speed was bottlenecked by branch mispredictions across mixed integer widths and the data dependency of computing the next offset, not byte order. Inside a real QUIC stack, integer decoding is buried anyway under UDP socket I/O, header protection removal, and AEAD encryption or decryption (AES-GCM or ChaCha20-Poly1305).

Had QUIC kept little-endian framing, a single packet would have bounced between byte orders three times: big-endian IP and UDP headers, little-endian QUIC headers and `CRYPTO` frame lengths, and big-endian [TLS 1.3](https://www.rfc-editor.org/rfc/rfc8446.html) handshake messages carried inside that frame:

{{< diagram >}}
{{< image src="quic-stack-endianness.svg" class="center" inline="true" >}}
{{< /diagram >}}

Protocols that stand on their own outside the IETF/TLS stack can still pick little-endian cleanly. [WireGuard](https://www.wireguard.com/protocol/) uses little-endian fields in fixed-layout headers, including a 64-bit packet counter in transport data messages that feeds straight into ChaCha20-Poly1305's little-endian nonce, and it doesn't wrap TLS frames. QUIC had to live alongside forty years of big-endian protocols and packet tooling. With byte-swapping down to a single CPU instruction, keeping the wire consistent was worth far more than saving an instruction nobody could measure in a profile.
