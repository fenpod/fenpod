---
title: External inspiration (UTM, Quickemu)
description: Reference projects for QEMU display, SPICE, and VM launch patterns.
---

# External inspiration: UTM and Quickemu

Reference implementations — not dependencies. See also root **`AGENTS.md`**.

## UTM (primary for macOS + SPICE)

- https://github.com/utmapp/UTM
- QEMU fork: https://github.com/utmapp/qemu
- CocoaSpice: https://github.com/utmapp/CocoaSpice
- [Architecture](https://github.com/utmapp/UTM/blob/main/Documentation/Architecture.md), [Graphics](https://github.com/utmapp/UTM/blob/main/Documentation/Graphics.md)

UTM uses **SPICE** as the QEMU frontend, rendered via **CocoaSpice → Metal**. USB, multi-display, and guest SPICE agents (clipboard, resize) are why SPICE is chosen over VNC.

Fenpod **automate** path does not enable SPICE; it uses **ramfb** + **fenpod-agent** (`launch.py`).

## Quickemu (Linux-first)

- https://github.com/quickemu-project/quickemu
- [SPICE wiki](https://github.com/quickemu-project/quickemu/wiki/05-Advanced-quickemu-configuration)

**Borrow:** QEMU flag patterns, ARM64 `ramfb`, Linux SPICE (`--display spice`, `spicy`, vdagent).

**Do not borrow for core product:** macOS SPICE (disallowed in Quickemu), **Win11 ARM64 on Apple Silicon** (poor fit; not Quickemu's focus).

## SPICE comparison

| | UTM (macOS) | Quickemu (Linux) | Fenpod |
|--|-------------|------------------|--------|
| SPICE in QEMU | Yes | Yes | No (today) |
| Host viewer | CocoaSpice | spicy / remote-viewer | N/A |
| ARM64 ramfb | Yes | Yes | Yes |
