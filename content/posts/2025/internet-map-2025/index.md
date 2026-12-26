---
categories: ["article", "project", "dataviz"]
tags: ["dataviz", "internet-map", "internet", "networking", "fiber-optics", "map", "world", "infrastructure", "peeringdb", "leaflet", "javascript"]
keywords: ["interactive internet map", "live internet map", "internet infrastructure map", "internet visualized", "global internet map", "internet exchange map", "internet exchange point map", "internet map of the world", "ixp map", "internet node map", "internet hub locations", "submarine cable map"]
series: ["Internet Map"]
date: "2025-06-16"
description: "Interactive map of the Internet showing the evolution of 599 undersea fiber cables and global Internet Exchange Points (IXPs) with yearly animation."
cover: "cover.png"
images: ["posts/internet-map-2025/cover.png"]
featuredalt: "A screenshot of the new interactive internet map, showing undersea cables and peering cities across Europe."
featuredpath: "date"
linktitle: ""
title: "Visualizing the Internet (2025)"
slug: "internet-map-2025"
type: "posts"
canonical_url: https://kmcd.dev/posts/internet-map-2025/
---

{{< tip-box >}}
**2026 update:** The interactive map at [map.kmcd.dev](https://map.kmcd.dev/) now layers BGP routing tables and IPv4 address ownership on top of cables and IXPs. Read the full breakdown in [Visualizing the Internet (2026)](/posts/internet-map-2026/).
{{< /tip-box >}}

It has been a yearly tradition of mine to scrape public data to make maps of the Internet's physical infrastructure. The focus is generally on fiber optic cables and Internet Exchange Points (IXPs), where networks plug into each other. In previous years, the map was in the form of static images and, last year, a video. This year, though, I've created a live interactive map at [**map.kmcd.dev**](https://map.kmcd.dev). You can pan around the world and look back in time to see what the state of the infrastructure was in the past.

{{< diagram >}}
<a href="https://map.kmcd.dev" target="_blank">
{{< image src="screenshot.png" alt="Map of the Internet" >}}
</a>
{{< /diagram >}}

## What The Map Shows

### What's Missing From the Picture

Everything here comes from public datasets, which means that the map doesn't include neat data like realtime bandwidth stats or anything similar to that. The city peering numbers come from [PeeringDB](https://www.peeringdb.com/), and that only covers publicly advertised connections at IXPs. There's an incentive to keep this data up-to-date but, still, this data might be more dated and inaccurate than we'd like. We're also completely missing paid transit links.

Terrestrial fiber is completely missing from this map. There's actually a few reasons for this. It's very hard data to get, since it's very proprietary and the permits needed to build these links (if they exist) are extremely local, so there'd be a lot of extremely time consuming data gathering. Another reason is that it's... boring? This fiber travels alongside major highways and rail lines. I think the full view of this data looks remarkably like the road system. And third, it's a lot of data for no real use.

### Submarine Cables

The lines across the oceans are [submarine communications cables](https://en.wikipedia.org/wiki/Submarine_communications_cable). These are bundles of fiber optic cables laid across the ocean floor by specialized cable ships, and repaired by underwater robots when they get damaged. As of the start of 2025, there are **599** cables in the dataset totaling **1,602,092 kilometers**.

{{< diagram >}}
{{< image src="alwayshasbeen.png" alt="Map of the Internet" >}}
{{< /diagram >}}

#### Vulnerabilities and Sabotage

Undersea cables have armor near the coast, though fishing boats and dragged anchors still break them pretty regularly. Over the last couple of years there have been a lot more suspicious cuts in the news, which is probably why more people have been checking out this map. Here are a few of the recent ones:

| Date | Incident | Region |
| :--- | :--- | :--- |
| Feb 2023 | [Matsu Islands blackout](https://www.vice.com/en/article/taiwan-internet-cables-matsu-china/) | Taiwan Strait |
| Oct 2023 | [Balticconnector & telecom cables (*Newnew Polar Bear*)](https://jamestown.org/program/strangers-on-a-seabed-sino-russian-collaboration-on-undersea-cable-sabotage-operations/) | Baltic Sea |
| Dec 2023 & Dec 2024 | [Gulf of St. Lawrence cable cuts](https://www.cbc.ca/news/canada/nova-scotia/bell-subsea-fibre-optic-cable-newfoundland-1.7461963) | Nova Scotia / Newfoundland |
| Feb 2024 | [Red Sea cuts (*Rubymar* anchor)](https://www.csis.org/analysis/red-sea-cable-damage-reveals-soft-underbelly-global-economy) | Red Sea |
| Nov 2024 | [C-Lion1 & BCS East-West Interlink (*Yi Peng 3*)](https://www.cbsnews.com/news/undersea-cables-cut-europe-finland-germany-hint-russia-sabotage/) | Baltic Sea |
| Dec 2024 | [Estlink 2 & Baltic telecom cables (*Eagle S*)](https://apnews.com/article/nato-france-russia-baltic-cables-ships-damage-764964a275530915c2cc5af1125ec125) | Baltic Sea |
| Jan 2025 | [Trans-Pacific Express cut (*Shunxin 39*)](https://www.twz.com/news-features/taiwan-coast-guard-blames-chinese-owned-ship-for-cutting-undersea-communications-cable) | Near Taiwan |

### Internet Exchange Points (IXPs)

The map shows [Internet Exchange Points](https://www.cloudflare.com/learning/cdn/glossary/internet-exchange-point-ixp/) (IXPs) as circles. An IXP is just a special datacenter that other datacenters run fiber lines to. From there, networks interconnect and exchange traffic with each other.

Large network hubs like Frankfurt or Amsterdam evolve over time. They form because large content companies like Google or Meta have a presence there and peer openly with others. This makes it appealing for local ISPs to connect to the exchange so that their customers can experience lower latency while also paying less to private transit providers. This sometimes begins a virtuous cycle where more ISPs and providers peering at a location makes it more appealing for others to join as well.

{{< d2 >}}
direction: down

content_providers: "Content & Services" {
  netflix: "Netflix" {
    icon: "images/icons/netflix-icon.svg"
  }
  google: "Google" {
    icon: "images/icons/google-icon.svg"
  }
  aws: "AWS Cloud" {
    icon: "images/icons/amazon_aws-icon.svg"
  }
}

consumers: "Internet Users" {
  icon: "data:image/svg+xml,%3Csvg viewBox='0 0 24 24' fill='none' stroke='currentColor' stroke-width='2' xmlns='http://www.w3.org/2000/svg'%3E%3Cpath d='M3 9l9-7 9 7v11a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2z'/%3E%3Cpolyline points='9 22 9 12 15 12 15 22'/%3E%3C/svg%3E"
}

ixp: "Internet Exchange Point\n(e.g., DE-CIX Frankfurt)" {
  shape: cloud
}
content_providers -> ixp: "Direct Peering\n(Often free / cheaper)"
ixp -> consumers

transit: "Paid Transit Provider" {
  icon: "data:image/svg+xml,%3Csvg viewBox='0 0 24 24' fill='none' stroke='currentColor' stroke-width='2' xmlns='http://www.w3.org/2000/svg'%3E%3Cline x1='12' y1='1' x2='12' y2='23'/%3E%3Cpath d='M17 5H9.5a3.5 3.5 0 0 0 0 7h5a3.5 3.5 0 0 1 0 7H6'/%3E%3C/svg%3E"
}
content_providers -> transit: "Expensive Paid Transit\n(Often Slower Path)" {
  style: {
    stroke-dash: 4 # Dashed line for a less direct route
  }
}
transit -> consumers {
  style: {
    stroke-dash: 4 # Dashed line for a less direct route
  }
}
{{< /d2 >}}

## The World in 2025

In 2025, we have **31 new cables** totaling over 144 thousand kilometers of new fiber optic cables. That's roughly 3 and a half times the circumference of the Earth, which is actually insane for one year of buildout. Here are the five longest cables:

| Cable | Length | Route | Operators |
| :--- | :--- | :--- | :--- |
| [Bifrost](https://www.submarinenetworks.com/en/systems/trans-pacific/bifrost) | 19,888 km | Singapore, Indonesia, Philippines, Guam, North America | Meta, Keppel, Telin |
| [Echo](https://www.submarinenetworks.com/en/systems/trans-pacific/echo/echo-cable-system-overview) | 17,184 km | U.S., Guam, Indonesia, Singapore | Google, Meta |
| [Firmina](https://www.submarinenetworks.com/en/systems/brazil-us/firmina) | 14,517 km | U.S. East Coast, Brazil, Uruguay, Argentina | Google |
| [TPU](https://www.submarinenetworks.com/en/systems/trans-pacific/tpu) | 13,470 km | U.S., Taiwan, Philippines | Google |
| [JUNO](https://www.submarinenetworks.com/en/systems/trans-pacific/juno) | 11,710 km | Japan, U.S. | Seren Juno Network |

## Regional Peering Numbers

Europe is the leader in public peering with a collective capacity of **1.5 Pbit/s**. Asia and North America are in the second tier of regions with 400 Tbit/s of peering bandwidth each. We then have South America at 313 Tbit/s.

```mermaid
pie title Peering Capacity by Region (2025)
    "Europe": 1500
    "Asia": 430
    "North America": 403
    "South America": 313
    "Africa": 67.9
    "Oceania": 67.2
```

Here are the top five peering cities in the 2025 data:

- **Amsterdam, NL**: 200 Tbit (+12.7 Tbit)
- **Frankfurt, DE**: 166 Tbit (+8.19 Tbit)
- **São Paulo, BR**: 157 Tbit (+3.16 Tbit)
- **London, GB**: 113 Tbit (+3.21 Tbit)
- **Tokyo, JP**: 90.2 Tbit (+2.18 Tbit)

I was a little surprised to see São Paulo right behind Frankfurt and ahead of London, though it lines up with how much new cable capacity (like Firmina) has been landing in South America.

## How the Interactive Version Works

All of my previous versions of the map were static SVGs. But my ambitions for the map hit head-first into limitations with SVGs. I wanted smooth panning and zooming. I wanted dynamic cable and city scaling. And I just generally wanted more interactivity, which eventually became way too much to do in an SVG. The new map uses [Leaflet](https://leafletjs.com/) for rendering a tile-based map. My Go scripts that pull data from [TeleGeography](https://telegeography.com/) and [PeeringDB](https://www.peeringdb.com/) didn't actually change much.

{{< diagram >}}
{{< image src="expand.png" alt="Map of the Internet" >}}
{{< /diagram >}}

If you share screenshots or link the map somewhere, please credit [map.kmcd.dev](https://map.kmcd.dev), the same way I credit [TeleGeography](https://telegeography.com/) and [PeeringDB](https://www.peeringdb.com/).
