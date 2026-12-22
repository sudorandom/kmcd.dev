---
categories: ["article"]
tags: ["morse-code", "technology", "history", "telegraph", "project", "binary"]
date: "2025-07-22T10:00:00Z"
description: "How Morse code works, how it compares to binary code, and an interactive Morse code speed typer (morse.kmcd.dev) to test your WPM."
cover: "cover.png"
images: ["/posts/morse/cover.png"]
featuredalt: ""
featuredpath: "date"
linktitle: ""
title: "Morse Code"
slug: "morse"
type: "posts"
---

I'm continuing my journey into discovering more about older technology by making silly games. This time, I made a website that allows you to test your speed skills in the most useful skill ever! Morse code! Now you can test your skills in writing and interpreting morse code! And it even gives you your (likely abysmal) words per minute (wpm). (Plus, it's great practice for [Keep Talking and Nobody Explodes](https://keeptalkinggame.com/))

Try the [interactive Morse code typer](https://morse.kmcd.dev) at [https://morse.kmcd.dev](https://morse.kmcd.dev), or check out the [learning page](https://morse.kmcd.dev/learn) if you need a refresher.

{{< diagram width="500px" >}}
<a href="https://morse.kmcd.dev" target="_blank">
{{< image src="screenshot.png" alt="Screenshot of morse.kmcd.dev" >}}
</a>
{{< /diagram >}}

## What is Morse Code?

Morse code has always interested me. You can turn flashes of light or beeps into letters and numbers. You only need dots and dashes to transcode pretty much any message. The most popular message in morse code is three dots, three dashes and three dots. That sequence translates into **SOS**. It's a fun fact that SOS doesn't actually mean anything. It was picked as a distress signal because it was simple and easy to memorize.

{{< morse-viz "... --- ..." "SOS" >}}

## Timing

It matters how long you pause in between dots and dashes. The silence between the signals is arguably more important because of this. Morse code timing is all scaled off of how long a dot is.

A dot is one unit. A dash is 3 units. The space between letters in a word is 3 units long. The space between words is 7 units long. Humans are generally more forgiving with this timing, but this scale allows for faster communication while maintaining accuracy.

## The Morse Alphabet

Common English letters like E and T get the shortest codes, while rarer letters get longer sequences.

{{< morse_table >}}

{{< diagram width="500px" >}}
{{< image src="operators.png" alt="Illustration of telegraph operators" >}}
{{< /diagram >}}

## A Few Morse Examples

- **K (`-.-`)** is used at the end of a transmission to say "over" or "go ahead."

    {{< morse-viz "_._" "K" >}}

- **73** and **88** are ham radio shorthand for "Best regards" and "Love and kisses."

    {{< morse-viz "--... ...--" "73" >}}
    {{< morse-viz "---.. ---.." "88" >}}

- **"What hath God wrought"** was the first official telegraph message Samuel Morse sent on May 24, 1844, from Washington, D.C., to Baltimore.

    {{< morse-viz ".-- .... .- -" "WHAT" >}}
    {{< morse-viz ".... .- - ...." "HATH" >}}
    {{< morse-viz "--. --- -.." "GOD" >}}
    {{< morse-viz ".-- .-. --- ..- --. .... -" "WROUGHT" >}}

## Across the Atlantic

Before the transatlantic telegraph cable started working reliably in 1866, messages between London and New York had to cross the ocean by ship and took at least 10 days each way. That single copper wire is the ancestor of the hundreds of undersea fiber-optic cables we have now.

You can see the modern network on my [**interactive map of undersea fiber-optic cables**](https://map.kmcd.dev/). If you've been following my side projects, you might have seen this link coming.

{{< diagram width="500px" >}}
<a href="https://map.kmcd.dev" target="_blank">
{{< image src="map.png" alt="Map of the Internet" >}}
</a>
{{< /diagram >}}
