# Design Document: Game Boy Emulator

## Overview

This document describes the architecture and component design for a DMG Game Boy emulator in Go with SDL2. The emulator is split into a platform-independent core (`gameboy/` package) and an SDL2 platform layer (`platform/` package). The core package has zero SDL2 dependencies, enabling full unit testing and property-based testing of all emulation logic.

The emulation loop runs in `gameboy.go`: step the CPU, then tick all subsystems (PPU, APU, timers) by the number of T-cycles the CPU consumed. Interrupts are checked between instructions. The platform layer calls into the core each frame, reads the framebuffer, and presents it via SDL2.

This design prioritizes correctness over performance. Scanline-based PPU rendering (not pixel FIFO) is used for simplicity. Audio uses SDL2's `QueueAudio` rather than callbacks to avoid Go/C interop complexity.

### Key Design Decisions

1. **Scanline renderer, not pixel FIFO** — the PPU renders one complete scanline at a time during Mode 3, rather than emulating the pixel FIFO pipeline. This is simpler to implement and sufficient for passing Blargg tests and running most games. Pixel FIFO can be added later for edge-case accuracy.

2. **T-cycle granularity throughout** — all timing is in T-cycles (4.194304 MHz). Every CPU instruction returns its T-cycle cost. Subsystems are ticked by that cost after each instruction. This avoids M-cycle/T-cycle conversion bugs.

3. **Core package has zero platform dependencies** — `gameboy/` imports only the Go standard library. The PPU writes to an internal `[160*144]uint8` framebuffer (palette indices). The platform layer maps indices to colors and blits to SDL2.

4. **Interfaces for testability** — the MMU uses a `MemoryRegion` interface so subsystems can be stubbed in tests. The cartridge uses an `MBC` interface so different bank controllers are interchangeable.

5. **OAM DMA lives in the MMU** — since DMA is a memory transfer operation, it's implemented as part of the MMU rather than a separate component. The MMU tracks DMA state and restricts access during transfer.

6. **Single-file opcode tables split by prefix** — `opcodes.go` contains the 256 unprefixed instructions, `opcodes_cb.go` contains the 256 CB-prefixed instructions. Each is a lookup table of function pointers indexed by opcode byte.

7. **Save files use `.sav` convention** — battery-backed cartridge RAM is persisted to `{rom_name}.sav` alongside the ROM file, matching the convention used by other emulators.

## Architecture

### High-Level Flow

```mermaid
flowchart TD
    A[main.go] --> B[Load ROM into Cartridge]
    B --> C[Initialize GameBoy]
    C --> D[Main Loop]
    D --> E[SDL2 Poll Events]
    E --> F[Update Joypad State]
    F --> G[GameBoy.RunFrame]
    G --> H{70224 T-cycles elapsed?}
    H -- No --> I[CPU.Step]
    I --> J[Tick PPU, APU, Timers by cycles]
    J --> K[Check & Service Interrupts]
    K --> H
    H -- Yes --> L[Renderer.DrawFrame from PPU framebuffer]
    L --> M[Audio.QueueSamples from APU buffer]
    M --> D
```

### Core Architecture

```mermaid
flowchart LR
    CPU <--> MMU
    MMU <--> PPU
    MMU <--> APU
    MMU <--> Timer
    MMU <--> Joypad
    MMU <--> Serial
    MMU <--> Cartridge
    MMU <--> InterruptController

    subgraph "gameboy/ package"
        CPU
        MMU
        PPU
        APU
        Timer
        Joypad
        Serial
        Cartridge
        InterruptController
    end
```

### Platform Architecture

```mermaid
flowchart LR
    subgraph "platform/ package"
        Renderer
        Input
        Audio
    end

    GameBoy --> Renderer
    GameBoy --> Audio
    Input --> GameBoy

    Renderer -- "reads framebuffer" --> PPU
    Audio -- "reads sample buffer" --> APU
    Input -- "updates button state" --> Joypad
```

## Components and Interfaces

### `gameboy/gameboy.go`

Top-level coordinator that owns all subsystems and runs the emulation loop.

```go
type GameBoy struct {
    CPU        *CPU
    MMU        *MMU
    PPU        *PPU
    APU        *APU
    Timer      *Timer
    Joypad     *Joypad
    Serial     *Serial
    Interrupts *InterruptController
    Cartridge  *Cartridge
}

func NewGameBoy(rom []byte) (*GameBoy, error)
func (gb *GameBoy) RunFrame()          // Run exactly one frame (70224 T-cycles)
func (gb *GameBoy) Step() int          // Execute one CPU instruction, tick subsystems, return T-cycles
```

### `gameboy/cpu.go`

```go
type CPU struct {
    A, B, C, D, E, H, L uint8
    F                    Flags  // Z, N, H, C packed in upper nibble
    SP, PC               uint16
    IME                  bool   // Interrupt Master Enable
    Halted               bool
    IMEScheduled         bool   // EI delays IME by one instruction
}

type Flags struct {
    Z, N, H, C bool
}

func NewCPU() *CPU                          // Initialize to Post_Boot_State
func (c *CPU) Step(mmu *MMU) int            // Fetch, decode, execute; return T-cycles
func (c *CPU) AF() uint16                   // Read register pair
func (c *CPU) SetAF(v uint16)              // Write register pair (F lower 4 bits masked)
// BC, DE, HL pairs follow same pattern
```

### `gameboy/opcodes.go` and `gameboy/opcodes_cb.go`

```go
type OpcodeFunc func(cpu *CPU, mmu *MMU) int  // Returns T-cycles

var opcodeTable [256]OpcodeFunc     // opcodes.go — unprefixed
var cbOpcodeTable [256]OpcodeFunc   // opcodes_cb.go — CB-prefixed
```

### `gameboy/mmu.go`

```go
type MMU struct {
    Cartridge  *Cartridge
    PPU        *PPU
    APU        *APU
    Timer      *Timer
    Joypad     *Joypad
    Serial     *Serial
    Interrupts *InterruptController
    WRAM       [0x2000]uint8
    HRAM       [0x7F]uint8
    BootROM    []byte          // nil if no boot ROM
    BootROMEnabled bool
    DMAActive  bool
    DMASource  uint16
    DMAOffset  uint8
}

func NewMMU() *MMU
func (m *MMU) Read(addr uint16) uint8
func (m *MMU) Write(addr uint16, value uint8)
func (m *MMU) TickDMA(cycles int)           // Progress DMA transfer
```

### `gameboy/ppu.go`

```go
type PPUMode uint8

const (
    ModeHBlank PPUMode = 0
    ModeVBlank PPUMode = 1
    ModeOAM    PPUMode = 2
    ModeDraw   PPUMode = 3
)

type PPU struct {
    VRAM        [0x2000]uint8
    OAM         [0xA0]uint8
    Framebuffer [160 * 144]uint8  // Palette indices 0-3
    LCDC        uint8             // 0xFF40
    STAT        uint8             // 0xFF41
    SCY, SCX    uint8             // 0xFF42, 0xFF43
    LY, LYC     uint8            // 0xFF44, 0xFF45
    BGP         uint8             // 0xFF47
    OBP0, OBP1  uint8            // 0xFF48, 0xFF49
    WY, WX      uint8            // 0xFF4A, 0xFF4B
    Mode        PPUMode
    Cycles      int               // T-cycles accumulated in current mode
    WindowLine  int               // Internal window line counter
}

func NewPPU() *PPU
func (p *PPU) Tick(cycles int, interrupts *InterruptController)  // Advance PPU state
func (p *PPU) ReadRegister(addr uint16) uint8
func (p *PPU) WriteRegister(addr uint16, value uint8)
```

### `gameboy/apu.go`

```go
type APU struct {
    NR10, NR11, NR12, NR13, NR14 uint8  // Channel 1
    NR21, NR22, NR23, NR24       uint8  // Channel 2
    NR30, NR31, NR32, NR33, NR34 uint8  // Channel 3
    NR41, NR42, NR43, NR44       uint8  // Channel 4
    NR50, NR51, NR52              uint8  // Control
    WaveRAM [16]uint8                    // 0xFF30–0xFF3F
    Buffer  []float32                    // Output sample buffer
}

func NewAPU() *APU
func (a *APU) Tick(cycles int)
func (a *APU) ReadRegister(addr uint16) uint8
func (a *APU) WriteRegister(addr uint16, value uint8)
func (a *APU) DrainBuffer() []float32   // Returns and clears accumulated samples
```

### `gameboy/timer.go`

```go
type Timer struct {
    DIV        uint16   // Internal 16-bit counter; upper 8 bits exposed as 0xFF04
    TIMA       uint8    // 0xFF05
    TMA        uint8    // 0xFF06
    TAC        uint8    // 0xFF07
}

func NewTimer() *Timer
func (t *Timer) Tick(cycles int, interrupts *InterruptController)
func (t *Timer) ReadRegister(addr uint16) uint8
func (t *Timer) WriteRegister(addr uint16, value uint8)
```

### `gameboy/joypad.go`

```go
type Joypad struct {
    Rows    [2]uint8   // [0] = D-pad, [1] = buttons (bits: 0=pressed)
    Select  uint8      // Which row is selected (P14/P15)
}

func NewJoypad() *Joypad
func (j *Joypad) Read() uint8
func (j *Joypad) Write(value uint8)
func (j *Joypad) Press(button Button, interrupts *InterruptController)
func (j *Joypad) Release(button Button)

type Button uint8
const (
    ButtonA Button = iota
    ButtonB
    ButtonSelect
    ButtonStart
    ButtonRight
    ButtonLeft
    ButtonUp
    ButtonDown
)
```

### `gameboy/serial.go`

```go
type Serial struct {
    Data    uint8    // 0xFF01
    Control uint8    // 0xFF02
    Output  []byte   // Accumulated output bytes
}

func NewSerial() *Serial
func (s *Serial) ReadRegister(addr uint16) uint8
func (s *Serial) WriteRegister(addr uint16, value uint8)
func (s *Serial) GetOutput() string   // Returns accumulated output as string
```

### `gameboy/interrupts.go`

```go
type InterruptController struct {
    IF uint8   // 0xFF0F — interrupt flags (requested)
    IE uint8   // 0xFFFF — interrupt enable
}

const (
    IntVBlank  uint8 = 1 << 0
    IntLCDSTAT uint8 = 1 << 1
    IntTimer   uint8 = 1 << 2
    IntSerial  uint8 = 1 << 3
    IntJoypad  uint8 = 1 << 4
)

func NewInterruptController() *InterruptController
func (ic *InterruptController) Request(flag uint8)          // Set bit in IF
func (ic *InterruptController) Pending() uint8              // Returns IF & IE
func (ic *InterruptController) ServiceHighest(cpu *CPU, mmu *MMU) int  // Returns 20 T-cycles if serviced, 0 otherwise
```

### `gameboy/cartridge.go`

```go
type MBC interface {
    Read(addr uint16) uint8
    Write(addr uint16, value uint8)
    RAMData() []byte              // For save file persistence
    LoadRAM(data []byte)          // Restore from save file
}

type Cartridge struct {
    ROM     []byte
    Title   string
    MBCType uint8
    MBC     MBC
}

func NewCartridge(rom []byte) (*Cartridge, error)  // Parses header, creates appropriate MBC
```

MBC implementations: `mbc_none.go`, `mbc1.go`, `mbc3.go` (created as needed in Phase 4).

### `platform/renderer.go`

```go
type Renderer struct {
    Window   *sdl.Window
    Renderer *sdl.Renderer
    Texture  *sdl.Texture
}

func NewRenderer(title string, scale int) (*Renderer, error)
func (r *Renderer) DrawFrame(framebuffer *[160 * 144]uint8)
func (r *Renderer) Destroy()
```

### `platform/input.go`

```go
type Input struct {
    KeyMap map[sdl.Keycode]Button
}

func NewInput() *Input
func (i *Input) HandleEvent(event sdl.Event, joypad *Joypad, interrupts *InterruptController) bool  // Returns false on quit
```

### `platform/audio.go`

```go
type Audio struct {
    DeviceID sdl.AudioDeviceID
}

func NewAudio() (*Audio, error)
func (a *Audio) QueueSamples(samples []float32)
func (a *Audio) Destroy()
```

## Data Models

### Memory Map

| Address Range | Size | Component | Notes |
|---------------|------|-----------|-------|
| 0x0000–0x3FFF | 16 KB | Cartridge ROM Bank 0 | Fixed |
| 0x4000–0x7FFF | 16 KB | Cartridge ROM Bank N | Switchable via MBC |
| 0x8000–0x9FFF | 8 KB | VRAM | Tiles + tile maps |
| 0xA000–0xBFFF | 8 KB | External RAM | Cartridge, switchable via MBC |
| 0xC000–0xDFFF | 8 KB | WRAM | |
| 0xE000–0xFDFF | ~8 KB | Echo RAM | Mirror of 0xC000–0xDDFF |
| 0xFE00–0xFE9F | 160 B | OAM | Sprite attributes |
| 0xFEA0–0xFEFF | 96 B | Unusable | Returns 0x00 |
| 0xFF00–0xFF7F | 128 B | I/O Registers | See I/O map below |
| 0xFF80–0xFFFE | 127 B | HRAM | Accessible during DMA |
| 0xFFFF | 1 B | IE Register | Interrupt enable |

### I/O Register Map (key registers)

| Address | Name | Component |
|---------|------|-----------|
| 0xFF00 | P1/JOYP | Joypad |
| 0xFF01–0xFF02 | SB, SC | Serial |
| 0xFF04–0xFF07 | DIV, TIMA, TMA, TAC | Timer |
| 0xFF0F | IF | Interrupts |
| 0xFF10–0xFF3F | NR10–NR52, Wave RAM | APU |
| 0xFF40–0xFF4B | LCDC, STAT, SCY, SCX, LY, LYC, DMA, BGP, OBP0, OBP1, WY, WX | PPU |
| 0xFF46 | DMA | OAM DMA trigger |
| 0xFF50 | BOOT | Boot ROM disable |
| 0xFFFF | IE | Interrupts |

### Post-Boot State

| Register | Value |
|----------|-------|
| A | 0x01 |
| F | 0xB0 (Z=1, N=0, H=1, C=1) |
| B | 0x00 |
| C | 0x13 |
| D | 0x00 |
| E | 0xD8 |
| H | 0x01 |
| L | 0x4D |
| SP | 0xFFFE |
| PC | 0x0100 |

### Save File Format

Battery-backed cartridge RAM is saved as raw bytes to `{rom_filename}.sav`. No header or metadata — just the raw RAM contents. This matches the convention used by most Game Boy emulators, making save files interchangeable.

## Correctness Properties

### Property 1: CPU cycle accounting is exact

*For any* valid instruction sequence, the sum of T-cycles returned by each `CPU.Step()` call SHALL equal the expected total according to the LR35902 instruction timing table.

**Validates: Requirements 1.3**

### Property 2: Register pair consistency

*For any* write to a register pair (AF, BC, DE, HL), reading the individual registers SHALL return the corresponding high and low bytes, and vice versa. The lower 4 bits of F SHALL always be 0.

**Validates: Requirements 2.1, 2.2, 2.4**

### Property 3: Memory bus routing is complete

*For any* address in 0x0000–0xFFFF, `MMU.Read` and `MMU.Write` SHALL route to exactly one component without panic or undefined behavior.

**Validates: Requirements 3.1–3.10**

### Property 4: Frame timing is constant

*For any* frame, `RunFrame()` SHALL execute exactly 70224 T-cycles (±0 tolerance).

**Validates: Requirements 5.3**

### Property 5: PPU mode sequence is correct

*For any* scanline 0–143, the PPU SHALL transition through modes 2 → 3 → 0 in order. For scanlines 144–153, the PPU SHALL be in mode 1.

**Validates: Requirements 5.1, 5.2**

### Property 6: Interrupt priority ordering

*For any* combination of pending interrupts (IF & IE), `ServiceHighest` SHALL service the lowest-numbered bit (highest priority) first.

**Validates: Requirements 6.1, 6.2**

### Property 7: DMA restricts memory access

*For any* memory access during an active OAM_DMA, only HRAM (0xFF80–0xFFFE) SHALL be accessible to the CPU.

**Validates: Requirements 3.11, 3.12**

### Property 8: Timer DIV increments at fixed rate

*For any* sequence of `Timer.Tick(n)` calls totaling 256 T-cycles, DIV SHALL increment by exactly 1.

**Validates: Requirements 7.1**

### Property 9: Joypad read reflects selected row

*For any* combination of button states, reading the joypad register SHALL return the correct bits for the currently selected row (D-pad or action buttons).

**Validates: Requirements 8.1, 8.2, 8.3**

### Property 10: Cartridge header parsing is correct

*For any* valid ROM with a recognized MBC type, `NewCartridge` SHALL return a Cartridge with the correct title, MBC type, and functional MBC implementation.

**Validates: Requirements 10.1, 10.2**

### Property 11: Sprite limit per scanline

*For any* OAM configuration, the PPU SHALL render at most 10 sprites per scanline, selecting by OAM index order.

**Validates: Requirements 4.5**

### Property 12: Save file round-trip

*For any* cartridge RAM contents, saving to a `.sav` file and loading it back SHALL produce identical RAM contents.

**Validates: Requirements 10.5**

## Error Handling

### Core Emulation

| Scenario | Behavior |
|----------|----------|
| Invalid ROM file (too small, missing header) | `NewCartridge` returns error with descriptive message |
| Unsupported MBC type | `NewCartridge` returns error listing the unsupported type |
| Read from unusable memory (0xFEA0–0xFEFF) | Returns 0x00, no error |
| Write to ROM area without MBC | Write is ignored silently |
| Save file missing on load | Start with empty cartridge RAM, no error |
| Save file wrong size | Log warning, start with empty cartridge RAM |

### Platform Layer

| Scenario | Behavior |
|----------|----------|
| SDL2 initialization failure | Return error from `NewRenderer`/`NewAudio`, program exits with message |
| Window close event | `HandleEvent` returns false, main loop exits cleanly |
| Audio device unavailable | Log warning, continue without audio |
| ROM file not found | Print error message and exit |

## Testing Strategy

### Unit Tests (Go `testing` package)

Every subsystem gets unit tests in its own `_test.go` file:

- **CPU**: Test each instruction category (loads, ALU, jumps, rotates, CB-prefix) for correct register/flag/cycle behavior.
- **MMU**: Test address routing to correct components, DMA transfer, echo RAM mirroring.
- **PPU**: Test mode transitions and timing, LY/LYC coincidence, scanline rendering output.
- **Timer**: Test DIV increment rate, TIMA overflow and reload, TAC frequency selection.
- **Joypad**: Test row selection and button state reading.
- **Interrupts**: Test priority ordering, IF/IE masking, service routine.
- **Cartridge**: Test header parsing, MBC bank switching logic.

### Property-Based Tests

Use Go's `testing/quick` or a PBT library for properties 1–12 defined above. Minimum 100 iterations per property.

Key PBT targets:
- CPU cycle counts for random instruction sequences (Property 1)
- Register pair read/write consistency (Property 2)
- Memory bus routing for all 65536 addresses (Property 3 — exhaustive)
- PPU mode state machine (Property 5)

### Integration Tests (Test ROMs)

- **Blargg cpu_instrs**: Run each of the 11 sub-tests, verify serial output contains "Passed".
- **Nintendo logo**: Verify framebuffer matches expected pixel pattern after boot sequence.
- Run tests in headless mode (no SDL2 window) using the core `gameboy/` package directly.

### Test Checkpoints

Aligned with implementation phases:
- After Phase 1: Blargg cpu_instrs passes (all 11 tests)
- After Phase 2: Nintendo logo renders correctly in framebuffer
- After Phase 3: Tetris runs (manual verification)
- After Phase 4: Pokémon Red runs with save/load (manual verification)
- After Phase 5: Mooneye test suite results documented
