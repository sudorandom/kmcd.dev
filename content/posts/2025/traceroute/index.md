---
categories: ["article"]
tags: ["networking", "icmp", "udp"]
date: "2025-12-09T10:00:00Z"
description: "Build a minimal traceroute tool from scratch in Go using raw sockets, IP TTL manipulation, and ICMP Time Exceeded packets to trace network hops."
cover: "cover.svg"
images: ["/posts/traceroute/cover.svg"]
featuredalt: ""
featuredpath: "date"
linktitle: ""
title: "Traceroute Tool from Scratch in Go"
slug: "traceroute"
type: "posts"
devtoSkip: true
canonical_url: https://kmcd.dev/posts/traceroute/
---

Personally, I think it is super cool that there's a way to see the actual routers your packets pass through on the way across the internet. `traceroute` prints each hop along the path to a host and tells you how long the round trip took. I wanted to see what it actually takes to build a minimal one from scratch in Go.

## ICMP

Traceroute relies on **ICMP (Internet Control Message Protocol)**, a network-layer protocol that routers and hosts use for diagnostics and error reports. It isn't meant for normal application data. In fact, a lot of routers rate-limit ICMP pretty hard because generating error packets takes more CPU than just forwarding regular traffic.

### Starting with `ping`

The ICMP tool most people already know is `ping`. It sends an **`ICMP Echo Request`** to a host and waits for an **`ICMP Echo Reply`** back. Here is a quick run against `google.com`:

```shell
$ ping google.com
PING google.com (192.0.0.88): 56 data bytes
64 bytes from 192.0.0.88: icmp_seq=0 ttl=64 time=88.471 ms
64 bytes from 192.0.0.88: icmp_seq=1 ttl=64 time=88.708 ms
64 bytes from 192.0.0.88: icmp_seq=2 ttl=64 time=88.535 ms
64 bytes from 192.0.0.88: icmp_seq=3 ttl=64 time=88.579 ms
^C
--- google.com ping statistics ---
4 packets transmitted, 4 packets received, 0.0% packet loss
round-trip min/avg/max/stddev = 88.471/88.573/88.708/0.087 ms
```

That tells you `google.com` is reachable and how long each round trip took. `traceroute` uses the same general mechanism, except it intentionally triggers **`ICMP Time Exceeded`** errors from intermediate routers by setting a low Time-To-Live (TTL) value in the IP header.

### IPv4 and ICMP Packet Layouts

Here is the IPv4 header layout. Most of it is standard routing metadata, and the main field we care about here is Time-To-Live (TTL):

{{< image src="ipv4-packet.svg" width="820px" class="center" inline="true" >}}

ICMP packets (like Echo Request, Echo Reply, and Time Exceeded) ride inside the payload of a normal IP packet. The ICMP header itself has a type, code, checksum, and (for Echo messages) an ID and sequence number:

{{< image src="icmp-packet.svg" width="820px" class="center" inline="true" >}}

One important detail: the TTL field belongs to the outer IPv4 header, not the ICMP payload. Routers look at the IP header to forward the packet and decrement the TTL, while ICMP is what carries the error reply back to us.

## How traceroute works

TTL sounds like it should be measured in seconds, though it is actually a hop counter. It is kind-of like a self-destruct counter so packets don't bounce around in routing loops forever. Every router along the way subtracts 1 from the TTL. When it hits 0, the router drops the packet and sends back an `ICMP Time Exceeded` message with its own IP address as the source.

Traceroute uses that behavior to walk the path one hop at a time:

1. **TTL = 1**: The first router decrements TTL to 0, drops the packet, and sends back `Time Exceeded`. Now we have hop 1.
2. **TTL = 2**: Hop 1 forwards it (TTL becomes 1), and hop 2 drops it at 0 and sends back `Time Exceeded`. Now we have hop 2.
3. **Keep incrementing**: We add 1 to the TTL on each round until a packet actually reaches the destination and gets a normal response.

### ICMP, UDP, and TCP Probes

Because TTL is part of the IP header, the exact protocol inside the probe packet doesn't change how intermediate routers behave. Different `traceroute` tools pick different probes:

- **UDP** (the default on Linux and macOS): sends UDP packets to a high, unused port. Intermediate routers send `ICMP Time Exceeded`. When the packet reaches the target, nothing is listening on that port, so the target replies with `ICMP Port Unreachable`, which tells traceroute we're done.
- **TCP**: sends a TCP SYN packet. Intermediate routers still send `ICMP Time Exceeded`, and the target answers with either `SYN/ACK` (port open) or `RST` (port closed).
- **ICMP** (the default on Windows `tracert` and in our Go code below): sends `ICMP Echo Requests` like `ping`. Routers reply with `ICMP Time Exceeded`, and the target replies with `ICMP Echo Reply`.

## Where it sits in the OSI model

The core TTL and ICMP pieces all live at **Layer 3 (Network)**. If you use UDP or TCP probes, the outgoing packet starts at Layer 4 (Transport), though the actual hop discovery still happens at Layer 3 via IP TTL expiration and ICMP errors.

| Layer.                   | Note             |
| :----------------------- | :--------------- |
| 7: Application           |                  |
| 6: Presentation          |                  |
| 5: Session               |                  |
| 4: Transport             |                  |
| 3: **Network (IP)**      | ← You are here.  |
| 2: Data Link             |                  |
| 1: Physical              |                  |

#### TTL Exhaustion

When TTL is 1, the packet stops at the first router and comes back as `ICMP Time Exceeded`:

```d2
direction: right

Client: Client {shape: person}
R1: "Router 1"

Client -> R1: "ICMP Echo Request (TTL=1)" {
  style.stroke: "#0075FF"
  style.stroke-width: 2
}
R1 -> Client: "ICMP Time Exceeded" {
  style.stroke: "#FFB300"
  style.stroke-width: 2
}
```

#### Symmetric Path

In the simple case, the reply comes back through the exact same routers:

```d2
direction: right

# Nodes
Client: Client {shape: person}
R1: "Router 1"
R2: "Router 2"
Server: Server {shape: cloud}

# Connections
Client -> R1 {style: {stroke: "#0075FF"; stroke-width: 2}}
R1 -> R2 {style: {stroke: "#0075FF"; stroke-width: 2}}
R2 -> Server {style: {stroke: "#0075FF"; stroke-width: 2}}

Server -> R2 {style: {stroke: "#4CAF50"; stroke-width: 2}}
R2 -> R1 {style: {stroke: "#4CAF50"; stroke-width: 2}}
R1 -> Client {style: {stroke: "#4CAF50"; stroke-width: 2}}
```

#### Asymmetric Routing

On the real internet, return packets do **not** have to follow the outbound path back. Routing decisions are made independently in each direction, so replies often take a completely different set of routers home:

```d2
direction: right

# Nodes
Client: Client {shape: person}
R1: "Router 1"
R2: "Router 2"
R3: "Router 3" {near: bottom-center}
Server: Server {shape: cloud}

# Connections
Client -> R1 {style: {stroke: "#0075FF"; stroke-width: 2}}
R1 -> R2 {style: {stroke: "#0075FF"; stroke-width: 2}}
R2 -> Server {style: {stroke: "#0075FF"; stroke-width: 2}}

Server -> R3 {style: {stroke: "#4CAF50"; stroke-width: 2}}
R3 -> R1 {style: {stroke: "#4CAF50"; stroke-width: 2}}
R1 -> Client {style: {stroke: "#4CAF50"; stroke-width: 2}}
```

When a route keeps flapping or dropping packets, I usually switch to [mtr](https://www.bitwizard.nl/mtr/) (My Traceroute), since it keeps running probes in a loop and shows packet loss and latency over time.

## Writing a Traceroute in Go

Go's `golang.org/x/net/icmp` package handles the raw ICMP framing for us. The whole program is just three parts: send an echo request with a specific TTL, read and validate the reply, and loop TTL from 1 upward.

### 1. Send the ICMP Probe

First we build an `ICMP Echo Request`. I put `os.Getpid() & 0xffff` into the `ID` field so we can match incoming replies back to this process, and use the current `ttl` as the sequence number. Then we set the IPv4 TTL on the connection and send it out:

```go
// Set the TTL for our outgoing packet
if err := c.IPv4PacketConn().SetTTL(ttl); err != nil {
    log.Fatalf("SetTTL failed: %s", err)
}

// Create an ICMP Echo Message
m := icmp.Message{
    Type: ipv4.ICMPTypeEcho, Code: 0,
    Body: &icmp.Echo{
        ID:   os.Getpid() & 0xffff, // Use process ID to uniquely identify this traceroute
        Seq:  ttl,                  // Use the TTL as the sequence number
        Data: []byte("HELLO-TRACEROUTE"),
    },
}
b, err := m.Marshal(nil)
if err != nil {
    log.Fatalf("Marshal failed: %s", err)
}

// Send the ICMP packet to the destination
if _, err := c.WriteTo(b, dstAddr); err != nil {
    log.Fatalf("WriteTo failed: %s", err)
}
```

### 2. Read and Validate the Reply

After sending, we set a read deadline so silent routers don't block the program forever, then parse whatever packet arrives.

One thing that trips people up with raw sockets is that your socket sees *all* ICMP traffic hitting the machine, including replies for a `ping` running in another terminal. You have to check that the reply matches your own process ID. For an `Echo Reply`, the ID is right on the body. For a `Time Exceeded` packet, the router embeds a copy of our original packet inside the error body, so we have to unpack that inner packet to read our ID back out. The full validation helper is in the complete file below.

```go
// Wait for a reply
reply := make([]byte, 1500) // 1500 is the standard MTU (Maximum Transmission Unit) for Ethernet
// ... set read deadline ...
n, peer, err := c.ReadFrom(reply)
if err != nil {
    // A timeout means we didn't hear back, continue to next TTL
    fmt.Printf("%d\t*\n", ttl)
    continue
}

// Parse the reply message
rm, err := icmp.ParseMessage(1, reply[:n]) // 1 for ICMPv4
// ... handle parse error ...
```

### 3. Loop Over TTLs

Wrap both steps in a `for` loop from TTL 1 to 64. Recording `time.Now()` right before `WriteTo` gives us the round-trip time (RTT) when the reply comes back. Then we switch on `rm.Type`: `Time Exceeded` is an intermediate router, and `Echo Reply` means we reached the destination.

```go
// Loop from TTL 1 up to a max number of hops (e.g., 64)
for ttl := 1; ttl <= 64; ttl++ {
    // ... (Code from Step 1: Craft and Send Probe) ...

    // ... (Code from Step 2: Receive and Validate Reply) ...
    
    elapsed := time.Since(start)

    // Check the type of the received ICMP message
    switch rm.Type {
    case ipv4.ICMPTypeEchoReply:
        // We've reached the final destination
        fmt.Printf("%d\t%v\t%v\n", ttl, peer, elapsed)
        return // We are done
    case ipv4.ICMPTypeTimeExceeded:
        // This is a reply from an intermediate router
        fmt.Printf("%d\t%v\t%v\n", ttl, peer, elapsed)
    default:
        // Other ICMP type
        fmt.Printf("%d\t%v\t%v (type %d)\n", ttl, peer, elapsed, rm.Type)
    }
}
```

### Full Go Implementation

Here is the complete file with the reply validation included:

{{% render-code file="go/traceroute.go" language="go" %}}
{{< aside >}}
See the full source at Github: {{< github-link file="go/traceroute.go" >}}.
{{</ aside >}}

### Running It

Save that as `traceroute.go` and pass a host to trace. Because it opens a raw ICMP socket, you need `sudo`:

```shell
sudo go run traceroute.go google.com
```

Here are some of my runs (from a VPN):
```shell
$ sudo go run traceroute.go kmcd.dev
Traceroute to kmcd.dev (172.64.80.1)
1       10.5.0.1        88.094958ms
2       87.249.138.252  88.137959ms
3       79.127.195.58   88.360125ms
4       45.134.215.17   89.163958ms
5       162.158.61.119  90.93775ms
6       172.64.80.1     88.631208ms
Destination reached.
```

This is CloudFlare's DNS service.
```shell
$ sudo go run traceroute.go 1.1.1.1
Traceroute to 1.1.1.1 (1.1.1.1)
1       10.5.0.1        109.916792ms
2       5.104.76.1      109.879916ms
3       78.152.53.114   110.688917ms
4       207.162.204.138 109.696958ms
5       1.1.1.1 109.922875ms
Destination reached.
```

Microsoft.com seems to block ICMP traffic, so we see a lot of timeouts after a certain point:
```shell
$ sudo go run traceroute.go microsoft.com
Traceroute to microsoft.com (13.107.246.35)
1       10.5.0.1        110.333709ms
2       5.104.76.1      114.67925ms
3       78.152.53.114   110.453333ms
4       141.136.111.141 121.163833ms
5       62.115.44.160   123.153875ms
6       *       *       *
7       62.115.140.169  125.062291ms
8       *       *       *
9       51.10.27.124    121.206958ms
10      104.44.231.105  121.929917ms
11      *       *       *
12      *       *       *
13      *       *       *
14      *       *       *
15      *       *       *
...
```

Those `* * *` rows are completely normal. Usually the router is fine; it's just configured to drop expired packets silently so it doesn't waste CPU on ICMP errors (or to avoid exposing internal hops).

### Why `sudo`?

You might notice that the stock `traceroute` on macOS or Linux usually runs fine as a normal user. That's mostly because the system binary is either setuid root or leans on OS-specific socket options like `net.ipv4.ping_group_range`. Our Go version calls `icmp.ListenPacket("ip4:icmp", ...)` to open a raw ICMP socket directly. Yes, you have to type `sudo`, which is slightly annoying, though it keeps the program small and avoids a bunch of per-OS boilerplate.

## Things You Could Add

If you wanted to expand this past a basic demo, there is plenty left to build:

- Reverse DNS lookups so hops print hostnames next to IP addresses.
- UDP and TCP probe options for networks that block ICMP.
- ASN lookups so you can see which networks hand traffic off to each other (for example, `Comcast` → `Tata Communications` → `Google`), which is usually more useful than raw IPs.
- Rough geo-location using router hostnames, WHOIS ranges, PeeringDB, or BGP tables.
- Goroutines to send probes concurrently, since waiting on hops one by one is fairly slow.
- Multiple probes per hop for average latency, packet loss, and spotting ECMP/multi-path routes.

I'll leave those as an exercise for the reader. And until then, just use [mtr](https://www.bitwizard.nl/mtr/), which already has most of these features!

## References

- [Varonis: What is Traceroute and How Does it Work?](https://www.varonis.com/blog/what-is-traceroute)
- [GeeksforGeeks: What is Traceroute?](https://www.geeksforgeeks.org/what-is-traceroute/)
- [Wikipedia: Traceroute](https://en.wikipedia.org/wiki/Traceroute)
- [Cloudflare: What is Traceroute?](https://www.cloudflare.com/learning/network-layer/what-is-traceroute/)
- [Go Package: `golang.org/x/net/icmp`](https://pkg.go.dev/golang.org/x/net/icmp)
