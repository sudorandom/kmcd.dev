---
title: "Polar Wing"
date: 2026-12-03
subtitle: "Dual-polarity vertical shoot-'em-up for the Game Boy Advance, written in Rust."
description: "Play Polar Wing in your browser via EmulatorJS (mGBA core) with keyboard, gamepad, or touch controls and automatic save persistence."
excerpt: "A dual-polarity vertical shoot-'em-up for Game Boy Advance emulators and real hardware. Flip between White and Black polarity to absorb matching bullets, build 3-of-a-kind enemy chains, and fire curved homing laser barrages across three chapters and boss fights. Built in Rust with agb and [OmniBuf](https://omnibuf.com) SRAM saves."
titleIcon: "fa-gamepad"
devtoSkip: true
outputs:
  - HTML
emulator:
  core: "gba"
  rom: "polar-wing.gba"
  romUrl: "https://github.com/sudorandom/polar-wing/releases/latest/download/polar-wing.gba"
  gameName: "Polar Wing"
  system: "Game Boy Advance"
  stack: "Rust + OmniBuf"
  badge: "GBA GAME"
  cartridge: "images/cartridges/polar-wing.png"
  cartridgeAlt: "Polar Wing Game Boy Advance cartridge"
  screenshot: "images/screenshots/polar-wing.png"
  screenshotAlt: "Screenshot of Polar Wing gameplay on Game Boy Advance"
  aspectRatio: "3 / 2"
  repo: "https://github.com/sudorandom/polar-wing"
  romReleases: "https://github.com/sudorandom/polar-wing/releases/latest"
  romDownload: "https://github.com/sudorandom/polar-wing/releases/latest/download/polar-wing.gba"
  controls:
    - button: "D-Pad"
      keys: "Arrow keys"
      action: "8-way ship movement"
    - button: "Hold A"
      keys: "Z"
      action: "Fire twin polarity lasers"
    - button: "B / L"
      keys: "X / Q"
      action: "Switch polarity (WHITE / BLACK)"
    - button: "R"
      keys: "E"
      action: "Release homing laser barrage"
    - button: "SELECT"
      keys: "V"
      action: "Switch BGM track (IDEAL, TRIAL, FAITH, APEX)"
    - button: "START"
      keys: "Enter"
      action: "Pause mission menu"
---

Flip between White and Black polarity on the fly. Matching bullets charge your energy gauge, opposite shots tear through your 3 px core, and your twin lasers deal double damage to opposite-polarity enemies.

Destroy enemies in same-color triplets to climb the chain multiplier, then unleash curved homing lasers when the charge bar turns gold. Written in Rust with `agb` across three choreographed chapters and multi-phase bosses, saving scores and stats to 32KiB SRAM via [OmniBuf](https://omnibuf.com).
