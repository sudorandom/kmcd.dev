---
title: "Color Me Something"
date: "2026-12-12T10:00:00Z"
categories: ["article", "project"]
tags: ["coloring", "apps", "kids", "react", "typescript", "protobuf", "open-source"]
keywords: ["color me something", "ad-free coloring app", "kids drawing app", "trace mode", "apple pencil coloring", "offline coloring book", "protobuf png metadata"]
description: "I got tired of ad-ridden, subscription-heavy coloring apps for kids, so I built Color Me Something: an ad-free, offline coloring and learn-to-draw studio."
cover: "cover.svg"
images: ["/posts/color-me-something/preview.png"]
slug: "color-me-something"
type: "posts"
canonical_url: https://kmcd.dev/posts/color-me-something/
devtoSkip: true
draft: true
---

I'm a parent of a 7 year old (soon to be 8) and I've become extremely frustrated with the quality of drawing and coloring apps for kids. Almost all of them are full of ads. The ones that aren't push constant upsells or insane weekly subscriptions (usually disguised as the exact button a kid is most likely to tap). Half the time the tools behave unintuitively anyway. They're packed with third-party tracking. And somehow almost none of them let you import or make your own coloring pages.

Today, I'm announcing an app my daughter has been using for a while (she's worked out most of the bugs for me). It's called **[Color Me Something](https://colormesomething.com)**. Right now it only lives on the web at [colormesomething.com](https://colormesomething.com), while I wait on Apple and Google store verification and review for the iOS, iPadOS, and Android apps.

{{< figure src="preview.png" alt="Color Me Something studio preview showing a mountain waterfall coloring page, trace mode, and freehand tools" caption="[Color Me Something](https://colormesomething.com) runs in the browser today, with iOS, iPadOS, and Android apps going through store review." loading="lazy" >}}

## Built to grow with your kid

One thing I like about this app is that it grows with your kid's abilities. For younger kids, you can open a simple page and just tap sections to fill them in. Pick a color, tap, done. The rest of the UI stays out of their way.

Past flood-fill, there's a crayon, pencil, marker, and ink pen for coloring freehand and trying to stay inside the lines. The black line art always stays on top of your strokes, so going slightly over an edge won't wreck the whole drawing. Each tool feels a bit different, and soft paper and crayon sounds respond to how fast you draw (with a mute toggle right on screen for airplanes or quiet rooms).

Eventually, tracing comes next. Trace Mode turns any coloring page into a faint blue guide underneath your strokes, and you can dial the opacity up or down depending on how much help they want. Children learn a lot from tracing lines. It builds the hand motions and muscle memory that actually carry over into drawing on their own. Apple Pencil pressure and tilt work here too, and the blue guide disappears on export so only your kid's lines end up in the saved picture.

Past tracing, there's a blank page for making something new. Once your kid gets to that point and starts asking for layers or custom brushes, please move them up to a more advanced drawing app. I recommend [Procreate](https://procreate.com/). It's worth it.

## A few unique features

Every brush stroke and fill gets logged locally, so you can open the stroke history view at any time to scrub through a visual timeline of the drawing, watch it replay from start to finish, or restore an earlier step and take the picture in a different direction. Saving builds on that same log. Exported images are completely normal PNG files you can print out or text to grandparents, except tucked inside a standard PNG metadata chunk is the full stroke history and original line art (compact gzipped Protobuf data under the hood). Drop that PNG into another copy of Color Me Something and the entire stroke history comes right back. No cloud account needed.

I bundled over 1,000 open-licensed coloring pages out of the box (animals, space, food, mythical creatures, holidays, and plenty of weird everyday stuff). Still, kids always want to color the one specific thing you don't have. You can upload your own photos or SVGs and the app turns them into black-and-white line art right on your device, or paste a link to a public GitHub image folder to pull a whole set straight into the gallery. Any page prints to real paper in one click too.

Everything stays local on your device and works offline. Hand an iPad to your kid in airplane mode and it just works. Back up an entire coloring book to a ZIP file whenever you want, flip on dark mode at night, and never deal with an account or third-party tracking.

{{< github-repo repo="sudorandom/colormesomething" description="Ad-free, offline coloring and learn-to-draw studio (MIT-licensed)." >}}

Give it a try at [colormesomething.com](https://colormesomething.com), and if your kids manage to find any bugs my daughter missed, let me know.
