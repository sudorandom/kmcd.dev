---
title: "{{ replace .File.ContentBaseName "-" " " | title }}"
date: {{ (time.AsTime .Date).UTC.Format "2006-01-02" }}
subtitle: ""
description: "Play {{ replace .File.ContentBaseName "-" " " | title }} in your browser via EmulatorJS with keyboard, gamepad, or touch controls and automatic save persistence."
excerpt: ""
titleIcon: "fa-gamepad"
devtoSkip: true
outputs:
  - HTML
emulator:
  core: "gba"
  rom: "{{ .File.ContentBaseName }}.gba"
  romUrl: "https://github.com/sudorandom/{{ .File.ContentBaseName }}/releases/latest/download/{{ .File.ContentBaseName }}.gba"
  gameName: "{{ replace .File.ContentBaseName "-" " " | title }}"
  system: "Game Boy Advance"
  stack: "Rust + OmniBuf"
  badge: "GBA GAME"
  cartridge: "images/cartridges/{{ .File.ContentBaseName }}.png"
  cartridgeAlt: "{{ replace .File.ContentBaseName "-" " " | title }} Game Boy Advance cartridge"
  screenshot: "images/screenshots/{{ .File.ContentBaseName }}.png"
  screenshotAlt: "Screenshot of {{ replace .File.ContentBaseName "-" " " | title }} gameplay on Game Boy Advance"
  aspectRatio: "3 / 2"
  repo: "https://github.com/sudorandom/{{ .File.ContentBaseName }}"
  romReleases: "https://github.com/sudorandom/{{ .File.ContentBaseName }}/releases/latest"
  romDownload: "https://github.com/sudorandom/{{ .File.ContentBaseName }}/releases/latest/download/{{ .File.ContentBaseName }}.gba"
  controls:
    - button: "D-Pad"
      keys: "Arrow keys"
      action: "Move"
    - button: "A"
      keys: "Z"
      action: "Action / confirm"
    - button: "B"
      keys: "X"
      action: "Cancel / secondary action"
    - button: "L / R"
      keys: "Q / E"
      action: "Shoulder buttons"
    - button: "SELECT"
      keys: "V"
      action: "Select"
    - button: "START"
      keys: "Enter"
      action: "Pause menu"
---

Describe the game here.
