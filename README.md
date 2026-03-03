# Game Boy Emulator

A DMG (original Game Boy) emulator written in Go with SDL2. Built as a learning project after completing a CHIP-8 emulator, applying the same architecture patterns at higher complexity.

## Status

🚧 **Work in progress** — currently implementing Phase 1 (CPU & Memory).

| Phase | Goal | Status |
|-------|------|--------|
| 1 | CPU & Memory — pass Blargg's cpu_instrs | In progress |
| 2 | Graphics — boot the Nintendo logo | Not started |
| 3 | Interaction — run Tetris | Not started |
| 4 | Cartridges & Audio — run Pokémon Red | Not started |
| 5 | Polish — boot ROM, Mooneye tests | Not started |

## Architecture

```
gameboy-emulator/
├── main.go              # Entry point, SDL2 main loop
├── gameboy/             # Core emulation (zero SDL2 dependencies)
│   ├── gameboy.go       # Top-level coordinator
│   ├── cpu.go           # Sharp LR35902 CPU
│   ├── opcodes.go       # Unprefixed instruction set
│   ├── opcodes_cb.go    # CB-prefixed bit operations
│   ├── mmu.go           # Memory bus and address routing
│   ├── ppu.go           # Pixel processing unit
│   ├── apu.go           # Audio processing unit
│   ├── timer.go         # System timers
│   ├── joypad.go        # Input handling
│   ├── serial.go        # Serial port stub
│   ├── interrupts.go    # Interrupt controller
│   └── cartridge.go     # ROM loading and MBC
├── platform/            # SDL2 integration
│   ├── renderer.go      # Window and display
│   ├── input.go         # Keyboard mapping
│   └── audio.go         # Audio output
├── roms/                # ROM files (gitignored)
└── docs/                # Documentation
```

The `gameboy/` package has zero SDL2 imports and is fully unit testable.

## Prerequisites

- Go 1.21+
- SDL2 development libraries

### macOS

```bash
brew install sdl2
```

### Ubuntu/Debian

```bash
sudo apt-get install libsdl2-dev
```

## Build & Run

```bash
go build -o gb-emu
./gb-emu path/to/rom.gb
```

## Controls

| Key | Button |
|-----|--------|
| Arrow keys | D-pad |
| Z | A |
| X | B |
| Enter | Start |
| Backspace | Select |

## Tests

```bash
# Run all unit tests
go test ./gameboy/... -v

# Run specific subsystem tests
go test ./gameboy/ -run TestCPU -v
go test ./gameboy/ -run TestMMU -v
```

## Hardware Emulated

| Component | Spec |
|-----------|------|
| CPU | Sharp LR35902, 4.19 MHz, ~500 instructions |
| RAM | 8 KB work RAM + 127 bytes high RAM |
| VRAM | 8 KB video RAM |
| Display | 160×144 pixels, 4 shades of gray |
| Audio | 4 channels: 2 pulse, 1 wave, 1 noise |
| Input | D-pad + A, B, Start, Select |
| Cartridge | ROM-only, MBC1, MBC3 (with RTC + battery save) |

## References

- [Pan Docs](https://gbdev.io/pandocs/) — The definitive Game Boy technical reference
- [GBEDG](https://hacktix.github.io/GBEDG/) — Game Boy Emulator Development Guide
- [gbops](https://izik1.github.io/gbops/) — Opcode quick-reference table
- [Blargg's test ROMs](https://github.com/retrio/gb-test-roms) — CPU and hardware tests
- [Mooneye test suite](https://github.com/Gekkio/mooneye-test-suite) — Accuracy-focused tests

## License

MIT
