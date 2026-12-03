---
title: "Bento Block"
date: 2026-12-01
subtitle: "Block-puzzle game for the Game Boy Advance, written in Rust."
description: "Play Bento Block in your browser via EmulatorJS (mGBA core) with keyboard, gamepad, or touch controls and automatic save persistence."
excerpt: "A block-puzzle game for Game Boy Advance emulators and real hardware. You place polyominoes from a three-piece tray onto an 8x8 board to clear full rows and columns, chaining clears for streak multipliers until no pieces fit. The whole ROM is written in Rust and stores save data in [OmniBuf](https://omnibuf.com), which is an absurd stack for a GBA game."
titleIcon: "fa-gamepad"
devtoSkip: true
outputs:
  - HTML
emulator:
  core: "gba"
  rom: "bento-block.gba"
  romUrl: "https://github.com/sudorandom/bento-block/releases/latest/download/bento-block.gba"
  gameName: "Bento Block"
  system: "Game Boy Advance"
  stack: "Rust + OmniBuf"
  badge: "GBA GAME"
  cartridge: "images/cartridges/bento-block.png"
  cartridgeAlt: "Bento Block Game Boy Advance cartridge"
  screenshot: "images/screenshots/bento-block.png"
  screenshotAlt: "Screenshot of Bento Block gameplay on Game Boy Advance"
  aspectRatio: "3 / 2"
  repo: "https://github.com/sudorandom/bento-block"
  romReleases: "https://github.com/sudorandom/bento-block/releases/latest"
  romDownload: "https://github.com/sudorandom/bento-block/releases/latest/download/bento-block.gba"
  controls:
    - button: "D-Pad"
      keys: "Arrow keys"
      action: "Move piece on the 8x8 board"
    - button: "A"
      keys: "Z"
      action: "Drop piece / confirm"
    - button: "L / R / B"
      keys: "Q / E / X"
      action: "Cycle between the three tray pieces"
    - button: "SELECT"
      keys: "V"
      action: "Switch background track"
    - button: "START"
      keys: "Enter"
      action: "Pause menu"
---

Place polyominoes from a three-piece tray onto an 8x8 board to clear full rows and columns. Chain clears for streak multipliers and keep the board open until no pieces fit.

The whole ROM is written in Rust and encodes its save state with [OmniBuf](https://omnibuf.com), which is an absurd stack for a Game Boy Advance game. Your high score and mid-run board state persist automatically in your browser's IndexedDB.
