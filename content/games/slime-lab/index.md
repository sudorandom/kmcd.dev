---
title: "Slime Lab"
date: 2026-12-02
subtitle: "16-bit RPG alchemy slime merge game for the Game Boy Advance, written in Rust."
description: "Play Slime Lab in your browser via EmulatorJS (mGBA core) with keyboard, gamepad, or touch controls and automatic save persistence."
excerpt: "A Suika-style alchemy merge game for Game Boy Advance emulators and real hardware. Drop and fuse 11 tiers of slimes and arcane relics inside a cast-iron cauldron to brew a crowned King Slime, running on 60 FPS fixed-point circle physics in Rust with [OmniBuf](https://omnibuf.com) SRAM saves."
titleIcon: "fa-gamepad"
devtoSkip: true
outputs:
  - HTML
emulator:
  core: "gba"
  rom: "slime-lab.gba"
  romUrl: "https://github.com/sudorandom/slime-lab/releases/latest/download/slime-lab.gba"
  gameName: "Slime Lab"
  system: "Game Boy Advance"
  stack: "Rust + OmniBuf"
  badge: "GBA GAME"
  cartridge: "images/cartridges/slime-lab.png"
  cartridgeAlt: "Slime Lab Game Boy Advance cartridge"
  screenshot: "images/screenshots/slime-lab.png"
  screenshotAlt: "Screenshot of Slime Lab gameplay on Game Boy Advance"
  aspectRatio: "3 / 2"
  repo: "https://github.com/sudorandom/slime-lab"
  romReleases: "https://github.com/sudorandom/slime-lab/releases/latest"
  romDownload: "https://github.com/sudorandom/slime-lab/releases/latest/download/slime-lab.gba"
  controls:
    - button: "D-Pad Left / Right"
      keys: "Arrow keys"
      action: "Move wizard hat horizontally"
    - button: "A"
      keys: "Z"
      action: "Drop slime / confirm menu selection"
    - button: "Hold B"
      keys: "X"
      action: "Slow precision aiming"
    - button: "L / R"
      keys: "Q / E"
      action: "Fine horizontal nudge"
    - button: "SELECT"
      keys: "V"
      action: "Switch BGM track (POTION, TAVERN, ARCANE, DUNGEON)"
    - button: "START"
      keys: "Enter"
      action: "Pause and save menu"
---

Drop slimes and arcane relics from a floating wizard hat into a cast-iron cauldron. Matching slimes fuse up through 11 tiers, from Mana Pips to Wyrm Eggs, all the way to a crowned King Slime. Merge two King Slimes for a Royal Fusion bonus.

Built in Rust with `agb` on zero-division Q24.8 fixed-point circle physics and four original 18157 Hz tracks. High scores, stats, audio settings, and paused cauldron runs are encoded as [OmniBuf](https://omnibuf.com) packets in 32KiB SRAM and persist in your browser's IndexedDB.
