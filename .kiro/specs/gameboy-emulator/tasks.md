# Implementation Plan: Game Boy Emulator

## Overview

Build a DMG Game Boy emulator in Go with SDL2, implemented bottom-up across 5 phases. Each phase ends with a validation milestone (test ROM or playable game). The core emulation (`gameboy/` package) has zero SDL2 dependencies. The platform layer (`platform/` package) handles rendering, input, and audio.

**Testing Strategy:**
- Unit tests per subsystem in `_test.go` files using Go's `testing` package
- Property-based tests using `testing/quick` for correctness properties (min 100 iterations)
- Integration tests via Blargg and Mooneye test ROMs run headlessly against the core package
- PBT checkpoints every 3-4 task groups
- Run all tests: `go test ./gameboy/... -v`

## Tasks

### Phase 1 — CPU & Memory

- [x] 1. Project Setup
  - [x] 1.1 Initialize Go module and directory structure
    - Run `go mod init gb-emu`
    - Create directories: `gameboy/`, `platform/`, `roms/`, `docs/`
    - Add `go-sdl2` dependency: `go get github.com/veandco/go-sdl2/sdl`
    - Create `.gitignore` with `/roms/`, `/gb-emu`
    - Create `main.go` with minimal SDL2 window init to verify build
    - _Requirements: N/A (project scaffolding)_

  - [x] 1.2 Verify SDL2 builds and runs
    - Compile and run: `go build -o gb-emu && ./gb-emu`
    - Confirm SDL2 window opens and closes cleanly
    - _Requirements: 13.3_

- [ ] 2. Interrupt Controller
  - [ ] 2.1 Implement InterruptController
    - New file: `gameboy/interrupts.go`
    - `InterruptController` struct with IF, IE registers
    - `Request(flag)` — set bit in IF
    - `Pending()` — return IF & IE
    - `AcknowledgeHighest()` — clear highest-priority IF bit, return vector address
    - Interrupt constants: `IntVBlank`, `IntLCDSTAT`, `IntTimer`, `IntSerial`, `IntJoypad`
    - _Requirements: 6.1, 6.2, 6.3, 6.4_

  - [ ] 2.2 Write unit tests for InterruptController
    - Test `Request` sets correct IF bit
    - Test `Pending` returns IF & IE
    - Test `AcknowledgeHighest` returns lowest-numbered set bit (highest priority)
    - Test `AcknowledgeHighest` clears the acknowledged bit in IF
    - Test with no pending interrupts returns `ok=false`
    - Test priority ordering with multiple pending interrupts
    - Run: `go test ./gameboy/ -run TestInterrupt -v`
    - _Requirements: 6.1, 6.2, 6.3, 6.4_

- [ ] 3. Memory Bus (MMU)
  - [ ] 3.1 Implement MMU with address routing
    - New file: `gameboy/mmu.go`
    - `MMU` struct with WRAM, HRAM, pointers to subsystems
    - `Read(addr)` — route by address range per memory map
    - `Write(addr, value)` — route by address range per memory map
    - Echo RAM mirroring (0xE000–0xFDFF → 0xC000–0xDDFF)
    - Unusable region (0xFEA0–0xFEFF) returns 0x00
    - VRAM/OAM access checks via `PPU.IsVRAMAccessible()` / `PPU.IsOAMAccessible()`
    - All subsystem pointers (PPU, APU, Timer, Joypad) are nil-safe: if nil, reads return 0xFF and writes are no-ops. This allows incremental construction — subsystems are wired in as they're implemented across phases.
    - _Requirements: 3.1, 3.2, 3.3, 3.4, 3.5, 3.6, 3.7, 3.8, 3.9, 3.10_

  - [ ] 3.2 Implement OAM DMA
    - Write to 0xFF46 triggers DMA: source = value × 0x100, copies 160 bytes to OAM
    - `TickDMA(cycles)` — progress transfer, ~160 M-cycles total
    - During DMA, restrict CPU access to HRAM only
    - _Requirements: 3.11, 3.12_

  - [ ] 3.3 Implement post-boot I/O register initialization
    - When no boot ROM: initialize all I/O registers to post-boot values per design doc table
    - LCDC=0x91, BGP=0xFC, STAT=0x85, IF=0xE1, all audio registers, etc.
    - _Requirements: 3.13_

  - [ ] 3.4 Write unit tests for MMU
    - Test read/write routing for each address range (WRAM, HRAM, echo RAM, unusable)
    - Test echo RAM mirrors correctly
    - Test unusable region returns 0x00
    - Test OAM DMA trigger and completion
    - Test HRAM-only access during DMA
    - Test post-boot I/O register values
    - Run: `go test ./gameboy/ -run TestMMU -v`
    - _Requirements: 3.1–3.13_

- [ ] 4. Property Test Checkpoint 1
  - [ ] 4.1 Write property-based tests for Properties 3, 6, 7
    - **Property 3: Memory bus routing** — for all addresses 0x0000–0xFFFF, Read/Write routes without panic (exhaustive)
    - **Property 6: Interrupt priority** — generate random IF/IE combinations; verify AcknowledgeHighest returns lowest set bit
    - **Property 7: DMA restricts access** — during active DMA, verify only HRAM reads succeed
    - Library: `testing/quick` with min 100 iterations (Property 3 is exhaustive: 65536 cases)
    - Run: `go test ./gameboy/ -run TestProperty -v`
    - _Validates: Requirements 3.1–3.12, 6.1, 6.2_

  - [ ] 4.2 Run all tests and verify no regressions
    - Run: `go test ./gameboy/... -v`
    - Fix any failures from tasks 1–3

- [ ] 5. CPU Registers and Core
  - [ ] 5.1 Implement CPU registers and initialization
    - New file: `gameboy/cpu.go`
    - `CPU` struct: A, B, C, D, E, H, L, F (uint8), SP, PC (uint16), IME, Halted, IMEScheduled
    - Flag constants: `FlagZ`, `FlagN`, `FlagH`, `FlagC`
    - Register pair accessors: `AF()`, `SetAF()`, `BC()`, `SetBC()`, `DE()`, `SetDE()`, `HL()`, `SetHL()`
    - Flag helpers: `GetZ()`, `SetZ()`, `GetN()`, `SetN()`, `GetH()`, `SetH()`, `GetC()`, `SetC()`
    - `NewCPU()` — initialize to post-boot state (A=0x01, F=0xB0, SP=0xFFFE, PC=0x0100, etc.)
    - `SetAF` masks lower 4 bits of F to 0
    - _Requirements: 2.1, 2.2, 2.3, 2.4_

  - [ ] 5.2 Implement CPU fetch/decode/execute loop
    - `Step(mmu)` — fetch opcode at PC, decode, execute, return T-cycles
    - When `Halted`: return 4 T-cycles, check if pending interrupt to wake
    - HALT wake with IME enabled: service interrupt via `ServiceInterrupt`
    - HALT wake with IME disabled: resume execution without servicing
    - `ServiceInterrupt(vector, mmu)` — disable IME, push PC to stack, set PC to vector, return 20 T-cycles
    - Handle `IMEScheduled` flag: enable IME after one instruction post-EI
    - _Requirements: 1.1, 1.3, 1.5, 1.6, 1.7, 1.10, 1.11_

  - [ ] 5.3 Write unit tests for CPU registers
    - Test post-boot register values
    - Test register pair read/write (AF, BC, DE, HL)
    - Test F register lower 4 bits always 0
    - Test flag helpers (GetZ/SetZ, etc.)
    - Test ServiceInterrupt pushes PC, jumps to vector, disables IME, returns 20 cycles
    - Run: `go test ./gameboy/ -run TestCPU -v`
    - _Requirements: 2.1, 2.2, 2.3, 2.4, 6.3, 6.5_

- [ ] 6. CPU Instructions — Unprefixed
  - [ ] 6.1 Implement unprefixed opcode table
    - New file: `gameboy/opcodes.go`
    - `OpcodeFunc` type: `func(cpu *CPU, mmu *MMU) int`
    - `var opcodeTable [256]OpcodeFunc`
    - Implement all 256 unprefixed opcodes grouped by category:
      - 8-bit loads (LD r,r / LD r,n / LD r,(HL) / LD (HL),r / LD (addr),A / etc.)
      - 16-bit loads (LD rr,nn / PUSH / POP / LD SP,HL / etc.)
      - 8-bit ALU (ADD, ADC, SUB, SBC, AND, XOR, OR, CP — register and immediate)
      - 16-bit ALU (ADD HL,rr / INC rr / DEC rr)
      - INC/DEC 8-bit
      - Rotates/shifts (RLCA, RRCA, RLA, RRA)
      - Jumps (JP, JR — conditional and unconditional)
      - Calls/returns (CALL, RET, RST — conditional and unconditional, RETI)
      - Misc (NOP, HALT, STOP, DI, EI, DAA, CPL, SCF, CCF)
    - Each opcode returns correct T-cycle count (variable for conditional branches)
    - Each opcode sets flags per LR35902 spec
    - HALT sets `cpu.Halted = true`
    - HALT bug: when IME disabled and interrupt pending, set flag to skip next PC increment (checks `mmu.Interrupts.Pending()`)
    - EI sets `cpu.IMEScheduled = true`
    - DI sets `cpu.IME = false`
    - _Requirements: 1.1, 1.3, 1.4, 1.5, 1.8, 1.9, 1.10, 1.11_

  - [ ] 6.2 Write unit tests for unprefixed opcodes
    - Test each instruction category: loads, ALU, jumps, calls/returns, misc
    - Test flag behavior for ALU operations (Z, N, H, C)
    - Test conditional branch taken vs not-taken cycle counts
    - Test HALT sets Halted flag
    - Test EI delayed IME enable
    - Test DI immediate IME disable
    - Run: `go test ./gameboy/ -run TestOpcode -v`
    - _Requirements: 1.1, 1.3, 1.4, 1.8, 1.9, 1.10, 1.11_

- [ ] 7. CPU Instructions — CB-Prefixed
  - [ ] 7.1 Implement CB-prefixed opcode table
    - New file: `gameboy/opcodes_cb.go`
    - `var cbOpcodeTable [256]OpcodeFunc`
    - Implement all 256 CB-prefixed opcodes:
      - Rotates: RLC, RRC, RL, RR (8 registers + (HL) = 8 variants each)
      - Shifts: SLA, SRA, SRL (8 variants each)
      - SWAP (8 variants)
      - BIT (test bit 0-7 × 8 registers = 64 variants)
      - RES (reset bit 0-7 × 8 registers = 64 variants)
      - SET (set bit 0-7 × 8 registers = 64 variants)
    - All return correct T-cycles (8 for register ops, 16 for (HL) ops)
    - _Requirements: 1.2, 1.3, 1.4_

  - [ ] 7.2 Write unit tests for CB-prefixed opcodes
    - Test rotate/shift operations with carry flag
    - Test BIT sets Z flag correctly
    - Test RES/SET modify correct bit
    - Test (HL) variants use 16 T-cycles
    - Run: `go test ./gameboy/ -run TestCBOpcode -v`
    - _Requirements: 1.2, 1.3, 1.4_

- [ ] 8. Property Test Checkpoint 2
  - [ ] 8.1 Write property-based tests for Properties 1, 2
    - **Property 1: CPU cycle accounting** — for random valid opcodes, verify returned T-cycles match expected timing table
    - **Property 2: Register pair consistency** — for random uint16 values, write to pair then read individual registers; verify consistency. Verify F lower 4 bits always 0
    - Library: `testing/quick` with min 100 iterations
    - Run: `go test ./gameboy/ -run TestProperty -v`
    - _Validates: Requirements 1.3, 2.1, 2.2, 2.4_

  - [ ] 8.2 Run all tests and verify no regressions
    - Run: `go test ./gameboy/... -v`
    - Fix any failures from tasks 5–7

- [ ] 9. Serial Port Stub
  - [ ] 9.1 Implement Serial port
    - New file: `gameboy/serial.go`
    - `Serial` struct: Data (0xFF01), Control (0xFF02), Output []byte
    - `ReadRegister` / `WriteRegister` for 0xFF01–0xFF02
    - On write to 0xFF02 with bit 7 and bit 0 set: capture Data byte to Output
    - `GetOutput()` returns accumulated bytes as string
    - _Requirements: 9.1, 9.2, 9.3_

  - [ ] 9.2 Write unit tests for Serial
    - Test write to 0xFF01 stores data
    - Test transfer trigger captures byte
    - Test output accumulation
    - Run: `go test ./gameboy/ -run TestSerial -v`
    - _Requirements: 9.1, 9.2, 9.3_

- [ ] 10. GameBoy Coordinator
  - [ ] 10.1 Implement GameBoy struct and emulation loop
    - New file: `gameboy/gameboy.go`
    - `GameBoy` struct owns all subsystems
    - `NewGameBoy(rom)` — create Cartridge, init all subsystems, wire MMU
    - `Step()` — CPU.Step, tick subsystems by consumed cycles (nil-safe: skip tick if subsystem is nil), check interrupts
    - `RunFrame()` — call Step() until 70224 T-cycles accumulated
    - In Phase 1, PPU/APU/Timer/Joypad will be nil — Step() still works, just runs CPU + interrupts + serial
    - _Requirements: 5.3_

  - [ ] 10.2 Implement Cartridge loading (ROM-only, no MBC)
    - New file: `gameboy/cartridge.go`
    - Parse header: title, MBC type, ROM size, RAM size
    - `MBC` interface: `Read`, `Write`, `RAMData`, `LoadRAM`
    - New file: `gameboy/mbc_none.go` — ROM-only cartridge (≤32 KB)
    - Return error for unsupported MBC types
    - _Requirements: 10.1, 10.2, 10.6_

  - [ ] 10.3 Write unit tests for GameBoy and Cartridge
    - Test NewGameBoy creates all subsystems
    - Test RunFrame executes exactly 70224 T-cycles
    - Test cartridge header parsing (title, MBC type)
    - Test ROM-only read returns correct bytes
    - Test unsupported MBC returns error
    - Run: `go test ./gameboy/ -run "TestGameBoy|TestCartridge" -v`
    - _Requirements: 5.3, 10.1, 10.2, 10.6_

- [ ] 11. Property Test Checkpoint 3
  - [ ] 11.1 Write property-based tests for Properties 4, 10
    - **Property 4: Frame timing** — run RunFrame(), verify exactly 70224 T-cycles consumed
    - **Property 10: Cartridge header parsing** — generate valid ROM headers; verify parsed title and MBC type match
    - Library: `testing/quick` with min 100 iterations
    - Run: `go test ./gameboy/ -run TestProperty -v`
    - _Validates: Requirements 5.3, 10.1, 10.2_

  - [ ] 11.2 Run all tests and verify no regressions
    - Run: `go test ./gameboy/... -v`
    - Fix any failures from tasks 9–10

- [ ] 12. Blargg cpu_instrs Validation
  - [ ] 12.1 Run Blargg cpu_instrs test ROM
    - Load each of the 11 individual test ROMs headlessly
    - Run until serial output contains "Passed" or "Failed" (or timeout)
    - Verify all 11 tests pass
    - Fix any CPU instruction bugs found
    - Note: Timer is not yet implemented — cpu_instrs tests don't require it, but if any sub-test hangs, check for timer dependency
    - Run: `go test ./gameboy/ -run TestBlargg -v -timeout 60s`
    - _Requirements: 16.1, 16.2_

### Phase 2 — Graphics

- [ ] 13. PPU Core and Background Rendering
  - [ ] 13.1 Implement PPU struct and mode state machine
    - New file: `gameboy/ppu.go`
    - `PPU` struct: VRAM, OAM, Framebuffer, all LCD registers, Mode, Cycles, WindowLine
    - `Tick(cycles, interrupts)` — advance cycle counter, transition modes:
      - Mode 2 (OAM scan): 80 T-cycles
      - Mode 3 (pixel transfer): 172 T-cycles (simplified, fixed for now)
      - Mode 0 (HBlank): remainder of 456 T-cycles
      - Mode 1 (VBlank): scanlines 144–153
    - Update LY each scanline, request VBlank interrupt on line 144
    - `IsVRAMAccessible()` / `IsOAMAccessible()` for MMU lockout
    - `ReadRegister` / `WriteRegister` for 0xFF40–0xFF4B
    - _Requirements: 5.1, 5.2, 5.3, 5.4, 5.7, 4.9, 4.10, 4.11_

  - [ ] 13.2 Implement background and window rendering
    - Render background layer: read tile map + tile data from VRAM, apply SCX/SCY scroll
    - Render window layer: when LCDC bit 5 enabled, overlay at WX/WY position
    - Track internal window line counter (increments only on scanlines where window is visible)
    - Apply BGP palette mapping to framebuffer
    - Handle LCDC bit 7: when LCD disabled, reset LY to 0, enter Mode 0
    - _Requirements: 4.1, 4.2, 4.3, 4.8, 4.11_

  - [ ] 13.3 Write unit tests for PPU
    - Test mode transitions: 2 → 3 → 0 for lines 0–143, mode 1 for 144–153
    - Test LY increments each scanline
    - Test VBlank interrupt requested at line 144
    - Test VRAM inaccessible during Mode 3
    - Test OAM inaccessible during Mode 2 and 3
    - Test LCD disable resets LY and mode
    - Test background tile rendering produces correct framebuffer pixels
    - Run: `go test ./gameboy/ -run TestPPU -v`
    - _Requirements: 4.1, 4.2, 4.3, 4.8, 4.9, 4.10, 4.11, 5.1–5.4, 5.7_

- [ ] 14. LCD STAT Interrupts
  - [ ] 14.1 Implement STAT interrupt sources
    - LYC coincidence: set STAT bit 2 when LY==LYC, trigger LCD_STAT if STAT bit 6 enabled
    - Mode 0 (HBlank) interrupt: trigger LCD_STAT if STAT bit 3 enabled
    - Mode 1 (VBlank) interrupt: trigger LCD_STAT if STAT bit 4 enabled
    - Mode 2 (OAM) interrupt: trigger LCD_STAT if STAT bit 5 enabled
    - STAT register read returns current mode in bits 0-1, coincidence flag in bit 2
    - _Requirements: 5.5, 5.6_

  - [ ] 14.2 Write unit tests for STAT interrupts
    - Test LYC coincidence sets flag and triggers interrupt
    - Test each mode transition triggers LCD_STAT when enabled
    - Test STAT read returns correct mode and coincidence bits
    - Run: `go test ./gameboy/ -run TestSTAT -v`
    - _Requirements: 5.5, 5.6_

- [ ] 15. Sprite Rendering
  - [ ] 15.1 Implement sprite rendering
    - Scan OAM for sprites on current scanline (by Y position)
    - Limit to 10 sprites per scanline, selected by OAM index order
    - Support 8×8 and 8×16 sprite sizes (LCDC bit 2)
    - Apply OBP0/OBP1 palette based on sprite attribute bit 4
    - Handle X-flip and Y-flip attribute bits
    - Sprite priority: lower X coordinate wins; if equal, lower OAM index wins
    - BG-to-OBJ priority: sprite attribute bit 7
    - Color index 0 in sprites is transparent
    - _Requirements: 4.4, 4.5, 4.6, 4.7, 4.8_

  - [ ] 15.2 Write unit tests for sprites
    - Test sprite visibility by Y position
    - Test 10-sprite-per-scanline limit
    - Test 8×8 and 8×16 sizes
    - Test X-flip and Y-flip
    - Test sprite priority (X coordinate, then OAM index)
    - Test BG priority bit
    - Test transparency (color 0)
    - Run: `go test ./gameboy/ -run TestSprite -v`
    - _Requirements: 4.4, 4.5, 4.6, 4.7_

- [ ] 16. Property Test Checkpoint 4
  - [ ] 16.1 Write property-based tests for Properties 5, 11, 13, 14
    - **Property 5: PPU mode sequence** — run PPU for full frame; verify mode sequence per scanline
    - **Property 11: Sprite limit** — generate random OAM configs; verify ≤10 sprites rendered per scanline
    - **Property 13: VRAM/OAM access** — for each PPU mode, verify access returns 0xFF when locked
    - **Property 14: LCD disable** — clear LCDC bit 7; verify LY=0 and Mode=0
    - Library: `testing/quick` with min 100 iterations
    - Run: `go test ./gameboy/ -run TestProperty -v`
    - _Validates: Requirements 4.5, 4.9, 4.10, 4.11, 5.1, 5.2_

  - [ ] 16.2 Run all tests and verify no regressions
    - Run: `go test ./gameboy/... -v`
    - Fix any failures from tasks 13–15

- [ ] 17. Platform Renderer and Nintendo Logo Validation
  - [ ] 17.1 Implement SDL2 renderer
    - New file: `platform/renderer.go`
    - `NewRenderer(title, scale)` — create SDL2 window and renderer
    - `DrawFrame(framebuffer)` — map palette indices 0-3 to grayscale, blit to texture, present
    - `Destroy()` — cleanup SDL2 resources
    - _Requirements: 12.1, 12.2, 12.3_

  - [ ] 17.2 Implement basic main loop
    - Update `main.go`: load ROM from CLI arg, create GameBoy, create Renderer
    - Main loop: poll events, RunFrame(), DrawFrame(), sleep for frame budget (16.74ms)
    - Handle window close → clean exit
    - _Requirements: 12.2, 13.3_

  - [ ] 17.3 Validate Nintendo logo
    - Boot a ROM without boot ROM (post-boot state)
    - Verify Nintendo logo tiles render correctly in framebuffer
    - _Requirements: 16.3_

### Phase 3 — Interaction

- [ ] 18. Joypad Input
  - [ ] 18.1 Implement Joypad
    - New file: `gameboy/joypad.go`
    - `Joypad` struct: button state rows, select register
    - `Read()` — return selected row bits (0 = pressed)
    - `Write(value)` — select D-pad (P14) or action buttons (P15)
    - `Press(button, interrupts)` — set button pressed, request Joypad interrupt
    - `Release(button)` — set button released
    - _Requirements: 8.1, 8.2, 8.3, 8.4_

  - [ ] 18.2 Implement platform input handler
    - New file: `platform/input.go`
    - `NewInput()` — default key mapping (arrow keys = D-pad, Z=A, X=B, Enter=Start, Backspace=Select)
    - `HandleEvent(event, joypad, interrupts)` — map SDL2 key events to Press/Release, return false on quit
    - Wire into main loop
    - _Requirements: 13.1, 13.2, 13.3_

  - [ ] 18.3 Write unit tests for Joypad
    - Test D-pad row selection and read
    - Test action button row selection and read
    - Test button press triggers Joypad interrupt
    - Test multiple buttons pressed simultaneously
    - Run: `go test ./gameboy/ -run TestJoypad -v`
    - _Requirements: 8.1, 8.2, 8.3, 8.4_

- [ ] 19. Timers
  - [ ] 19.1 Implement Timer
    - New file: `gameboy/timer.go`
    - `Timer` struct: DIV (uint16 internal), TIMA, TMA, TAC
    - `Tick(cycles, interrupts)` — increment internal DIV counter, increment TIMA at TAC-selected rate
    - TIMA overflow: reload from TMA, request Timer interrupt
    - `ReadRegister` — DIV returns upper 8 bits of internal counter
    - `WriteRegister` — write to DIV resets internal counter to 0
    - _Requirements: 7.1, 7.2, 7.3, 7.4_

  - [ ] 19.2 Write unit tests for Timer
    - Test DIV increments every 256 T-cycles
    - Test DIV reset on write
    - Test TIMA increment at each TAC frequency
    - Test TIMA overflow reloads TMA and requests interrupt
    - Test timer disabled when TAC bit 2 is 0
    - Run: `go test ./gameboy/ -run TestTimer -v`
    - _Requirements: 7.1, 7.2, 7.3, 7.4_

- [ ] 20. Property Test Checkpoint 5
  - [ ] 20.1 Write property-based tests for Properties 8, 9
    - **Property 8: Timer DIV rate** — tick with random cycle increments totaling 256; verify DIV increments by 1
    - **Property 9: Joypad read** — generate random button states and row selection; verify read returns correct bits
    - Library: `testing/quick` with min 100 iterations
    - Run: `go test ./gameboy/ -run TestProperty -v`
    - _Validates: Requirements 7.1, 8.1, 8.2, 8.3_

  - [ ] 20.2 Run all tests and verify no regressions
    - Run: `go test ./gameboy/... -v`
    - Fix any failures from tasks 18–19

- [ ] 21. Tetris Validation
  - [ ] 21.1 Run Tetris
    - Load Tetris ROM, play through title screen and gameplay
    - Verify: graphics render correctly, input works, pieces fall at correct speed (timer-driven)
    - Manual verification — no automated test
    - _Requirements: 16.4_

### Phase 4 — Cartridges & Audio

- [ ] 22. MBC1
  - [ ] 22.1 Implement MBC1
    - New file: `gameboy/mbc1.go`
    - ROM bank switching: writes to 0x2000–0x3FFF select ROM bank (5-bit, bank 0 maps to 1)
    - RAM enable: writes to 0x0000–0x1FFF
    - RAM bank / upper ROM bits: writes to 0x4000–0x5FFF
    - Banking mode select: writes to 0x6000–0x7FFF
    - Support up to 2 MB ROM, 32 KB RAM
    - _Requirements: 10.3_

  - [ ] 22.2 Write unit tests for MBC1
    - Test ROM bank switching (bank 0 → 1 remapping, valid range)
    - Test RAM enable/disable
    - Test banking mode select
    - Run: `go test ./gameboy/ -run TestMBC1 -v`
    - _Requirements: 10.3_

- [ ] 23. MBC3 with Battery Save
  - [ ] 23.1 Implement MBC3
    - New file: `gameboy/mbc3.go`
    - ROM bank switching: writes to 0x2000–0x3FFF
    - RAM bank / RTC register select: writes to 0x4000–0x5FFF
    - RTC latch: writes to 0x6000–0x7FFF
    - RTC registers: seconds, minutes, hours, day counter, day carry/halt
    - _Requirements: 10.4_

  - [ ] 23.2 Implement battery-backed save/load
    - Save cartridge RAM to `{rom_name}.sav` on emulator exit
    - Load `.sav` file on startup if present
    - Handle missing save file (start with empty RAM)
    - Handle wrong-size save file (log warning, start empty)
    - _Requirements: 10.5_

  - [ ] 23.3 Write unit tests for MBC3 and save files
    - Test ROM/RAM bank switching
    - Test RTC register read/write
    - Test save file write and read-back (round-trip)
    - Test missing save file starts empty
    - Test wrong-size save file logs warning
    - Run: `go test ./gameboy/ -run "TestMBC3|TestSave" -v`
    - _Requirements: 10.4, 10.5_

- [ ] 24. Property Test Checkpoint 6
  - [ ] 24.1 Write property-based tests for Properties 10, 12
    - **Property 10: Cartridge header parsing** — generate valid headers with different MBC types; verify correct parsing
    - **Property 12: Save file round-trip** — generate random RAM contents; save and load; verify identical
    - Library: `testing/quick` with min 100 iterations
    - Run: `go test ./gameboy/ -run TestProperty -v`
    - _Validates: Requirements 10.1, 10.2, 10.5_

  - [ ] 24.2 Run all tests and verify no regressions
    - Run: `go test ./gameboy/... -v`
    - Fix any failures from tasks 22–23

- [ ] 25. Audio Processing Unit
  - [ ] 25.1 Implement APU
    - New file: `gameboy/apu.go`
    - `APU` struct: all NR registers, WaveRAM, sample Buffer
    - `Tick(cycles)` — advance channel state, generate samples at 44100 Hz
    - Channel 1: pulse with frequency sweep, envelope, duty cycle
    - Channel 2: pulse with envelope, duty cycle
    - Channel 3: wave channel using WaveRAM
    - Channel 4: noise with LFSR, envelope
    - Mix enabled channels to stereo based on NR51 panning
    - Master volume from NR50
    - NR52 bit 7: master enable/disable
    - `DrainBuffer()` — return and clear accumulated samples
    - `ReadRegister` / `WriteRegister` for 0xFF10–0xFF3F
    - _Requirements: 11.1, 11.2, 11.3, 11.4_

  - [ ] 25.2 Implement platform audio output
    - New file: `platform/audio.go`
    - `NewAudio()` — open SDL2 audio device at 44100 Hz, float32 format
    - `QueueSamples(samples)` — queue via `sdl.QueueAudio`
    - `Destroy()` — close audio device
    - Wire into main loop: after RunFrame, drain APU buffer and queue
    - _Requirements: 14.1, 14.2_

  - [ ] 25.3 Write unit tests for APU
    - Test NR52 master disable silences output
    - Test channel enable/disable
    - Test sample generation produces non-zero output for active channels
    - Test DrainBuffer clears buffer
    - Run: `go test ./gameboy/ -run TestAPU -v`
    - _Requirements: 11.1, 11.2, 11.3, 11.4_

- [ ] 26. Pokémon Red Validation
  - [ ] 26.1 Run Pokémon Red
    - Load Pokémon Red ROM (MBC3)
    - Verify: title screen, gameplay, audio, save/load
    - Manual verification — no automated test
    - _Requirements: 16.5_

### Phase 5 — Polish

- [ ]* 27. Boot ROM Support
  - [ ] 27.1 Implement boot ROM loading
    - Accept optional boot ROM file path via CLI flag
    - When provided: map boot ROM to 0x0000–0x00FF, start PC at 0x0000
    - Write to 0xFF50 unmaps boot ROM
    - When not provided: use post-boot state (existing behavior)
    - _Requirements: 15.1, 15.2, 15.3_

  - [ ] 27.2 Write unit tests for boot ROM
    - Test boot ROM mapped at startup
    - Test 0xFF50 write unmaps boot ROM
    - Test cartridge ROM visible at 0x0000–0x00FF after unmap
    - Run: `go test ./gameboy/ -run TestBootROM -v`
    - _Requirements: 15.1, 15.2, 15.3_

- [ ]* 28. Extended Test ROM Validation
  - [ ] 28.1 Run Mooneye test suite
    - Run available Mooneye tests headlessly
    - Document pass/fail results
    - Fix critical failures if feasible
    - _Requirements: 16.1_

- [ ] 29. Final Property Test Checkpoint
  - [ ] 29.1 Run full property-based test suite (Properties 1–14)
    - Verify all 14 properties pass
    - Run: `go test ./gameboy/ -run TestProperty -v`
    - _Validates: All requirements_

  - [ ] 29.2 Run full test suite and document results
    - Run: `go test ./gameboy/... -v && go test ./platform/... -v`
    - Document test coverage and any known failures

- [ ] 30. Documentation and Cleanup
  - [ ] 30.1 Final cleanup
    - Review and clean up code comments
    - Update README with build instructions, usage, key mappings, and test results
    - Ensure all files have consistent formatting (`gofmt`)
    - _Requirements: N/A (polish)_

## Notes

- The `gameboy/` package must never import `go-sdl2`. If a test needs SDL2, it belongs in `platform/`.
- **Nil-safe subsystems:** MMU and GameBoy.Step() handle nil subsystem pointers gracefully (reads return 0xFF, ticks are skipped). This allows building incrementally — Phase 1 runs with PPU/APU/Timer/Joypad as nil, Phase 2 adds PPU, Phase 3 adds Timer and Joypad, Phase 4 adds APU.
- Blargg's cpu_instrs is the Phase 1 gate — don't move to Phase 2 until all 11 sub-tests pass.
- Timer implementation (task 19) is needed before Tetris validation — Tetris uses timers for piece drop speed.
- MBC type detection in task 10.2 should reject unsupported types early so Phase 4 MBC implementations can be added incrementally.
- The APU (task 25) is the most complex single subsystem. Start with square wave channels 1 and 2, then add wave and noise. Getting approximate sound is more important than cycle-perfect audio.
- Save files (task 23.2) should be written on clean exit (window close) and could also auto-save periodically to prevent data loss on crash.
- Phase 5 tasks (27, 28) are marked optional — the emulator is fully functional after Phase 4.

### Task Completion Protocol

After completing each task:
1. **Check the checkbox** — mark the task as `[x]` in this file.
2. **Summarize what was done** — give a brief explanation of what was implemented, any decisions made, and any issues encountered.
3. **Propose a commit** — suggest a commit with the format: `task {task number}: {short description}` (e.g., `task 3: implement MMU with address routing and OAM DMA`). Wait for confirmation before committing.

### Future Features

- **Game Boy Color (CGB) support** — double-speed CPU, color palettes, VRAM bank switching, HDMA. Requires significant PPU and MMU changes. Depends on solid DMG implementation.
- **MBC5 support** — used by later Game Boy games. Similar to MBC1 but with 9-bit ROM bank register. Low effort once MBC interface exists.
- **Debugger** — step-through execution, breakpoints, memory viewer, register inspector. Could be a TUI overlay or separate window.
- **Pixel FIFO renderer** — replace scanline renderer for pixel-accurate timing. Needed for games that use mid-scanline PPU tricks.
- **Rewind / save states** — snapshot full emulator state for instant save/load and rewind. Requires serializing all subsystem state.
- **Game Shark / Game Genie cheat codes** — memory patching based on code input.
