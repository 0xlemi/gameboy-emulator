# Game Boy Emulator — Project Brief

## Goal

Build a DMG (original Game Boy) emulator in Go with SDL2. This is the next step after completing the CHIP-8 emulator, applying the same architecture patterns at higher complexity.

**Target milestones:**
1. Pass Blargg's CPU instruction tests
2. Boot the Nintendo logo scroll
3. Run Tetris (no MBC needed)
4. Run Pokémon Red (MBC3, full system test)

## Tech Stack

- **Language:** Go
- **Graphics/Input/Audio:** SDL2 via `go-sdl2`
- **Testing:** Go's built-in `testing` package + test ROMs

## Architecture

Same separation as CHIP-8, scaled up:

```
gameboy-emulator/
├── main.go              # Entry point, CLI, main loop
├── gameboy/             # Core emulation (NO SDL2)
│   ├── gameboy.go       # Top-level coordinator: step CPU → tick subsystems loop
│   ├── cpu.go           # Sharp LR35902 (Z80-like), ~500 instructions
│   ├── opcodes.go       # Unprefixed opcode lookup tables and execution
│   ├── opcodes_cb.go    # CB-prefixed bit operations
│   ├── mmu.go           # Memory management unit (bus, bank switching)
│   ├── ppu.go           # Pixel processing unit (scanline renderer)
│   ├── apu.go           # Audio processing unit (4 channels)
│   ├── timer.go         # System timer (DIV, TIMA, TMA, TAC)
│   ├── joypad.go        # 8-button input
│   ├── serial.go        # Serial port (stub for Blargg test output)
│   ├── interrupts.go    # Interrupt controller (5 types)
│   └── cartridge.go     # ROM loading, MBC1/MBC3
├── platform/            # SDL2 integration
│   ├── renderer.go      # 160x144 window rendering
│   ├── input.go         # Keyboard to joypad mapping
│   └── audio.go         # 4-channel audio output
├── roms/                # ROM files (gitignored)
└── docs/                # Documentation
```

**Key principle:** `gameboy/` has ZERO SDL2 imports. Fully unit testable.

## Game Boy Hardware Summary

| Component | Spec |
|-----------|------|
| CPU | Sharp LR35902, 4.19 MHz, ~500 instructions |
| RAM | 8 KB work RAM + 127 bytes high RAM |
| VRAM | 8 KB video RAM |
| Display | 160×144 pixels, 4 shades (white, light gray, dark gray, black) |
| Rendering | Tile-based: 8×8 tiles, background layer, window layer, 40 sprites |
| Audio | 4 channels: 2 pulse, 1 wave, 1 noise |
| Input | D-pad + A, B, Start, Select |
| Timers | DIV (always running), TIMA (configurable) |
| Interrupts | VBlank, LCD STAT, Timer, Serial, Joypad |
| Cartridge | Up to 8 MB ROM, optional RAM, various MBC types |

## Implementation Order

Bottom-up, same as CHIP-8:

**Phase 1 — CPU & Memory (get instructions running)**
1. Project setup (module, SDL2, directory structure)
2. MMU — memory bus, read/write routing, OAM DMA transfer (0xFF46)
3. CPU — registers, fetch/decode/execute, all instructions, cycle counting per instruction (including HALT/STOP)
4. Serial — stub to capture serial output (needed to read Blargg test results)
5. Interrupts — basic dispatcher (IME, IF, IE registers)
6. Pass Blargg's cpu_instrs test ROM

**Phase 2 — Graphics (see something on screen)**
7. PPU — tile fetching, background + window layer rendering, scanline timing (coupled to CPU cycles)
8. LCD — STAT register, mode transitions, LY/LYC
9. Sprites — OAM, sprite rendering, priority
10. Boot the Nintendo logo (skip boot ROM by initializing to post-boot state; add boot ROM support later in Phase 5)

**Phase 3 — Interaction (play a game)**
11. Joypad input
12. Timers (DIV, TIMA)
13. Run Tetris

**Phase 4 — Cartridges & Audio (full compatibility)**
14. MBC1 (most common mapper)
15. MBC3 (Pokémon, includes RTC) + battery-backed SRAM save/load to disk
16. APU — 4 sound channels
17. Run Pokémon Red

**Phase 5 — Polish**
18. Boot ROM support (optional, for the logo scroll animation)
19. Pass more test ROMs (Blargg, Mooneye)
20. Documentation and cleanup

## Workflow Preferences

Carried over from CHIP-8:

- **Specs first:** requirements.md → design.md → tasks.md in `.kiro/specs/`
- **Steering file:** `.kiro/context.md` with project conventions
- **Commit after each task** with format: `task {num}: {short description}`
- **Always ask before committing** — show message, wait for confirmation
- **Explain concepts when asked**, proceed with implementation when told to
- **Concise explanations** with tables and ASCII diagrams
- **Unit test each subsystem** before moving on

## Lessons from CHIP-8

1. **Binary name ≠ package name** — use `gb-emu` not `gameboy` to avoid conflicts
2. **Pixel format matters** — use `ABGR8888` for correct byte order on little-endian
3. **SDL2 audio callbacks are tricky in Go** — `QueueAudio` is simpler than C callbacks
4. **Gitignore carefully** — `/binary` not `binary` to avoid ignoring directories
5. **Test ROMs are essential** — Blargg's test suite is the Game Boy equivalent of Timendus

## Key References

- [Pan Docs](https://gbdev.io/pandocs/) — The definitive Game Boy technical reference
- [GBEDG](https://hacktix.github.io/GBEDG/) — Game Boy Emulator Development Guide
- [Blargg's test ROMs](https://github.com/retrio/gb-test-roms) — CPU and hardware tests
- [Mooneye test suite](https://github.com/Gekkio/mooneye-test-suite) — Accuracy-focused tests
- [Game Boy CPU Manual](http://marc.rawer.de/Gameboy/Docs/GBCPUman.pdf) — CPU instruction details
- [r/EmuDev](https://www.reddit.com/r/EmuDev/) — Community support
- [gbops](https://izik1.github.io/gbops/) — Quick-reference opcode table (encoding, flags, cycle counts)
