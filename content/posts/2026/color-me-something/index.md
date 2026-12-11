---
title: "Color Me Something"
date: "2026-12-11T09:00:00Z"
categories: ["article", "project"]
tags: ["coloring", "apps", "kids", "react", "typescript", "protobuf", "open-source"]
keywords: ["color me something", "ad-free coloring app", "kids drawing app", "trace mode", "apple pencil coloring", "offline coloring book", "protobuf png metadata"]
description: "I got tired of ad-ridden, subscription-heavy coloring apps for kids, so I built Color Me Something: an ad-free, offline coloring and learn-to-draw studio."
cover: "cover.svg"
ogImage: "preview.png"
images: ["/posts/color-me-something/preview.png"]
slug: "color-me-something"
type: "posts"
canonical_url: https://kmcd.dev/posts/color-me-something/
devtoSkip: true
---

I'm a parent of a 7 year old (soon to be 8) and I've become extremely frustrated with the quality of drawing and coloring apps for kids. Almost all of them are full of ads. The ones that aren't push constant upsells or insane weekly subscriptions. Half the time the tools behave unintuitively anyway. They're packed with third-party tracking. And somehow almost none of them let you import or make your own coloring pages.

Today, I'm announcing an app my daughter has been using for a while (she's worked out most of the bugs for me). It's called **[Color Me Something](https://colormesomething.com)**. You can use it in the browser right now at [colormesomething.com](https://colormesomething.com). The iOS and iPadOS app is currently in App Store review (with a [TestFlight beta](https://testflight.apple.com/join/2nHxdUJr) open now), and the Android app is going through Google Play's closed testing process (have an Android device? [Jump down to help test it](#help-test-the-mobile-apps)).

{{< app-cta
    web="https://colormesomething.com"
    webSub="Try it now"
    webLabel="Open Web App"
    ios="https://testflight.apple.com/join/2nHxdUJr"
    iosSub="TestFlight beta"
    iosLabel="App Store"
    iosBadge="Beta"
    android="#help-test-the-mobile-apps"
    androidSub="Closed beta"
    androidLabel="Google Play"
    androidBadge="Beta"
>}}

{{< figure src="preview.png" alt="Color Me Something studio preview showing a mountain waterfall coloring page, trace mode, and freehand tools" caption="[Color Me Something](https://colormesomething.com) runs in the browser today, with a TestFlight beta for iOS and iPadOS and closed testing on Android." loading="lazy" >}}

## Built to grow with your kid

One thing I like about this app is that it grows with your kid's abilities. For younger kids, you can open a simple page and just tap sections to fill them in. Pick a color, tap, done. The rest of the UI stays out of their way.

Past flood-fill, there's a crayon, pencil, marker, and ink pen for coloring freehand and trying to stay inside the lines. The black line art always stays on top of your strokes, so going slightly over an edge won't wreck the whole drawing. Each tool feels a bit different, and soft paper and crayon sounds respond to how fast you draw (with a mute toggle right on screen for airplanes or quiet rooms).

{{< figure src="coloring-light.png" alt="Color Me Something canvas in light mode showing a squirrel coloring page and the bottom dock with fill, pencil, ink pen, marker, crayon, eraser, and color swatches" caption="Tap-to-fill and freehand drawing tools tucked into a floating dock at the bottom." loading="lazy" >}}

Eventually, tracing comes next. Trace Mode turns any coloring page into a faint blue guide underneath your strokes, and you can dial the opacity up or down depending on how much help they want. Children learn a lot from tracing lines. It builds the hand motions and muscle memory that actually carry over into drawing on their own. Apple Pencil pressure and tilt work here too, and the blue guide disappears on export so only your kid's lines end up in the saved picture.

{{< figure src="trace-mode.png" alt="Trace Mode showing a faint blue iPad and apple guide with pencil strokes on top and the Sheet Mode popover open with Blue Guide enabled and strength set to 28%" caption="Trace Mode turns any coloring page into an adjustable blue guide underneath your strokes." loading="lazy" >}}

Past tracing, there's a blank page for making something new. Once your kid gets to that point and starts asking for layers or custom brushes, please move them up to a more advanced drawing app. I recommend [Procreate](https://procreate.com/). It's worth it.

## A few unique features

Every brush stroke and fill gets logged locally, so you can open the stroke history view at any time to scrub through a visual timeline of the drawing, watch it replay from start to finish, or restore an earlier step and take the picture in a different direction. Saving the image builds on that same log. Exported images are completely normal PNG files you can print out or text to grandparents, except tucked inside a standard PNG metadata chunk is the full stroke history and original line art. Drop that PNG into another copy of Color Me Something and the entire stroke history comes right back. No cloud account needed.

And for those of you who are curious: yes, I used Protobuf in this project. The PNG metadata chunk holds gzipped Protobuf data, and I used [delta-encoding](https://buf.build/blog/delta-encoding-in-protobuf) to save significantly on disk usage because stroke offsets are typically really close to each other. The techniques I write about are actually useful!

{{< ipad src="stroke-history.png" alt="Stroke history view on iPad showing a hatching dragon drawing with a visual filmstrip timeline at step 21 of 42, replay controls, and a Restore Here button" caption="Scrub through every fill and stroke on the visual timeline, replay the drawing, or branch from an earlier step." loading="lazy" >}}

I bundled over 1,000 open-licensed coloring pages out of the box (animals, space, food, mythical creatures, holidays, and plenty of weird everyday stuff), and any page prints to real paper in one click too.

{{< figure src="pages-gallery.png" alt="Pages gallery showing category filters, search bar, Import button, Blank Page free draw option, and a grid of open-licensed coloring pages" caption="Over 1,000 open-licensed pages bundled offline, plus a Blank Page option and custom photo or SVG import." loading="lazy" >}}

## Importing your own artwork

No matter how many pages you bundle, kids always ask for the one specific thing you don't have. You can upload individual SVGs, PNGs, or JPEGs straight from your device, or paste in a public GitHub folder full of images and load the whole repo into the gallery. A few repos from the [README](https://github.com/sudorandom/colormesomething#custom-github-packs--datasources) that work well:

- [Pokémon Dream World SVGs](https://github.com/PokeAPI/sprites/tree/master/sprites/pokemon/other/dream-world) (from `PokeAPI/sprites`)
- [Mega Doodles Pack](https://github.com/MariaLetta/mega-doodles-pack/tree/master/doodles/svg) (151 hand-drawn doodles)
- [Free Gophers Pack](https://github.com/MariaLetta/free-gophers-pack/tree/master/characters/svg) (for the Go fans out there)
- [OpenMoji](https://github.com/hfg-gmuend/openmoji/tree/master/black/svg) and [World Country Flags](https://github.com/hampusborgos/country-flags/tree/main/svg)

Most images you grab off the internet aren't ready to color as-is. I built a conversion step that runs locally in the app to strip colors and thick lines out of SVGs and vectorize raster images like PNGs and JPEGs into black-and-white outlines. It also pulls the dominant colors from the original image into the palette so you don't have to hunt for the right shades. It still needs some tweaking, honestly, though it's already come a pretty long way. Illustrations are by far the best input here. Photos with heavy lighting and shading are more hit-or-miss.

## Local-first and offline

Everything stays local on your device and works completely offline. Hand an iPad to your kid in airplane mode and it just works. On the upcoming iOS, iPadOS, and Android apps, drawings are written straight to the app's folder as normal PNG files, so your kid's artwork isn't locked inside some hidden database. You can grab those files directly, back up an entire coloring book to a ZIP file, switch on dark mode at night, and never deal with an account or third-party tracking.

{{< ipad src="my-book.png" alt="My Book library in dark mode on iPad showing saved coloring and trace-mode drawings stored locally on the device alongside Import and Backup (.zip) buttons" caption="My Book keeps every drawing on-device with one-click ZIP backups and dark mode." loading="lazy" >}}

Phones get the same setup, just tighter. You can snap the floating dock vertically along the edge so it stays out of the way while coloring on a smaller screen.

{{< columns >}}
{{< iphone src="iphone-color.png" alt="Color Me Something on iPhone showing a mountain waterfall coloring page in dark mode with the vertical floating tool dock snapped to the right edge" caption="Coloring on iPhone with the vertical dock." loading="lazy" >}}
{{< iphone src="iphone-pages.png" alt="Color Me Something pages gallery on iPhone showing Blank Page and bundled open-licensed coloring sheets" caption="Browsing bundled pages on a phone." loading="lazy" >}}
{{< iphone src="iphone-my-book.png" alt="Color Me Something My Book gallery on iPhone showing saved local drawings and Import and Backup (.zip) buttons" caption="My Book and local ZIP backups on iPhone." loading="lazy" >}}
{{< /columns >}}

## Features

- Apple Pencil and stylus support, plus a Pencil-only mode (no more accidentally making marks with your palm or hand)
- Download any coloring page
- Custom artwork, including some drawn by my daughter!
- Filling, coloring, tracing, and freehand drawing
- Keyboard shortcuts (on the web, or with a keyboard hooked up to your tablet)
- Complementary color picker alongside the standard modes (spectrum, grid of common colors, and hue/saturation/brightness sliders)
- Undo and redo
- Satisfying paper and drawing sounds

{{< columns >}}
{{< figure src="store-ipad-hero.png" alt="App Store preview for Color Me Something on iPad reading Free, No Ads, No Accounts: Just open and start coloring" caption="App Store preview for coloring mode on iPad." loading="lazy" >}}
{{< figure src="store-ipad-trace.png" alt="App Store preview for Color Me Something Trace Mode on iPad reading Learn to draw any page" caption="App Store preview for Trace Mode on iPad." loading="lazy" >}}
{{< /columns >}}

## Non-features

- Layers
- Custom brushes
- Selection-based fill
- Lasso tool
- Anything that pulls the experience too far away from actually coloring or drawing

## A few silly bugs along the way

My daughter turned out to be a pretty ruthless QA tester. A few of the funnier bugs we ran into over the last couple of days:

- Pinch-to-zoom on a touchscreen could randomly flip the entire coloring page upside down. Surprise!
- Some parts of the UI would trigger iPadOS Scribble in places it didn't make sense.
- If a touch event dropped mid-gesture, the canvas stayed permanently convinced your fingers were still glued to the glass with no way to undo it.
- The procedural rubber eraser sound effect was very loud and had to be turned way down.
- Near a screen edge, the floating dock would jitter back and forth between horizontal and vertical layouts. It just couldn't make up its mind.
- My SVG converter deleted all the animals' eyes and noses along with the colors.

## Help test the mobile apps

The iOS and iPadOS app is currently sitting in Apple App Store review, though you can already try it out through the [TestFlight public beta](https://testflight.apple.com/join/2nHxdUJr).

Android has different requirements that you can actually help me with! Google Play requires 12 closed testers to stay opted in for 14 days before I'm allowed to publish to the Play Store. Anyone with an Android phone or tablet and about 30 seconds can help get it over that line:

1. Join the [colormesomething-testers Google Group](https://groups.google.com/g/colormesomething-testers) (this gives your account access to the test track)
2. [Opt in and install from Google Play](https://play.google.com/apps/testing/com.colormesomething.app)

Stay opted in for the full 14 days and open the app at least once so Google counts it. Any bugs or feedback on either beta are welcome at [feedback@colormesomething.com](mailto:feedback@colormesomething.com).

{{< github-repo repo="sudorandom/colormesomething" description="Ad-free, offline coloring and learn-to-draw studio (MIT-licensed)." >}}

Give it a try at [colormesomething.com](https://colormesomething.com), and if your kids manage to find any bugs my daughter missed, let me know.
