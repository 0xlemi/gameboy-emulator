# Requirements Document

## Introduction

This document defines the requirements for a DMG (original Game Boy) emulator written in Go with SDL2. The emulator accurately reproduces the behavior of the Game Boy's Sharp LR35902 CPU, pixel processing unit, audio processing unit, timers, interrupts, joypad input, serial port, and cartridge memory bank controllers. The core emulation logic has zero SDL2 dependencies and is fully unit testable. The SDL2 platform layer handles rendering, audio output, and keyboard input.

The target is to pass Blargg's CPU instruction tests, boot the Nintendo logo, run Tetris, and run Pokémon Red with save support.

## Glossary

- **DMG**: The original Game Boy hardware model (dot matrix game).
- **LR35902**: The Sharp CPU used in the Game Boy — a Z80-like 8-bit processor with a 16-bit address bus.
- **MMU**: Memory Management Unit — the bus that routes CPU reads/writes to the correct hardware component based on address.
- **PPU**: Pixel Processing Unit — renders the 160×144 display using tiles, background, window, and sprite layers.
- **APU**: Audio Processing Unit — generates sound through 4 channels (2 pulse, 1 wave, 1 noise).
- **OAM**: Object Attribute Memory — 160 bytes storing attributes for up to 40 sprites.
- **OAM_DMA**: A hardware transfer that copies 160 bytes from a source address into OAM when 0xFF46 is written.
- **VRAM**: Video RAM — 8 KB of memory storing tile data and tile maps.
- **WRAM**: Work RAM — 8 KB of general-purpose RAM.
- **HRAM**: High RAM — 127 bytes of fast RAM at 0xFF80–0xFFFE, accessible during OAM_DMA.
- **MBC**: Memory Bank Controller — cartridge hardware that extends addressable ROM/RAM beyond the 16-bit address space.
- **MBC1**: The most common MBC type, supporting up to 2 MB ROM and 32 KB RAM.
- **MBC3**: MBC with real-time clock (RTC), used by Pokémon Red/Blue/Gold/Silver.
- **Scanline**: One horizontal line of the 160×144 display. The PPU renders one scanline at a time.
- **Tile**: An 8×8 pixel graphic element. The Game Boy display is composed of tiles.
- **Background_Layer**: A 256×256 pixel tile map that scrolls behind sprites, controlled by SCX/SCY registers.
- **Window_Layer**: A fixed overlay tile map used for HUDs and status bars, controlled by WX/WY registers.
- **Sprite**: A movable 8×8 or 8×16 pixel object defined in OAM, rendered on top of the background.
- **IME**: Interrupt Master Enable — global flag that enables/disables all interrupts.
- **IF**: Interrupt Flag register (0xFF0F) — bits set when an interrupt is requested.
- **IE**: Interrupt Enable register (0xFFFF) — bits set to allow specific interrupts.
- **VBlank**: Interrupt triggered when the PPU finishes rendering all 144 scanlines and enters vertical blank.
- **LCD_STAT**: Interrupt triggered by PPU mode transitions or LY/LYC coincidence.
- **HALT**: CPU instruction that stops execution until an interrupt occurs.
- **HALT_Bug**: Hardware bug where the CPU fails to increment PC after HALT when IME is disabled but an interrupt is pending.
- **DIV**: Divider register (0xFF04) — increments at 16384 Hz, resets to 0 on write.
- **TIMA**: Timer counter (0xFF05) — increments at a configurable rate, triggers Timer interrupt on overflow.
- **Serial_Port**: Communication interface at 0xFF01–0xFF02, used by Blargg test ROMs to output results.
- **Boot_ROM**: 256-byte ROM that runs on power-up, scrolls the Nintendo logo, then unmaps itself.
- **Post_Boot_State**: The register and memory values after the Boot_ROM finishes execution.
- **Blargg_Tests**: A suite of test ROMs that verify CPU instruction correctness and hardware timing.
- **Mooneye_Tests**: An accuracy-focused test ROM suite for edge-case hardware behavior.

## Requirements

### Requirement 1: CPU Instruction Execution

**User Story:** As a developer, I want the CPU to execute all LR35902 instructions correctly, so that Game Boy programs run as they would on real hardware.

#### Acceptance Criteria

1. WHEN the CPU fetches an opcode, THE CPU SHALL decode and execute the correct instruction from the full unprefixed instruction set (256 opcodes).
2. WHEN the CPU fetches opcode 0xCB, THE CPU SHALL decode and execute the correct instruction from the CB-prefixed instruction set (256 opcodes).
3. WHEN an instruction completes, THE CPU SHALL report the exact number of T-cycles consumed by that instruction.
4. WHEN an instruction modifies flags, THE CPU SHALL set the Z, N, H, and C flags according to the LR35902 specification.
5. WHEN the CPU executes HALT, THE CPU SHALL stop execution until an enabled interrupt is pending, consuming 4 T-cycles per Step() call while halted.
6. WHEN the CPU wakes from HALT with IME enabled, THE CPU SHALL service the interrupt normally (push PC, jump to vector).
7. WHEN the CPU wakes from HALT with IME disabled, THE CPU SHALL resume execution at the next instruction without servicing the interrupt.
8. WHEN the CPU executes HALT with IME disabled and an interrupt is pending (IF & IE != 0), THE CPU SHALL trigger the HALT_Bug: the next instruction's opcode byte is read twice (PC fails to increment).
9. WHEN the CPU executes STOP, THE CPU SHALL enter a low-power state until a joypad input occurs.
10. WHEN the CPU executes EI, THE CPU SHALL enable IME after the instruction following EI completes (delayed by one instruction).
11. WHEN the CPU executes DI, THE CPU SHALL disable IME immediately.

### Requirement 2: Registers

**User Story:** As a developer, I want the CPU registers to behave correctly, so that instructions operate on the right data.

#### Acceptance Criteria

1. THE CPU SHALL provide 8-bit registers A, B, C, D, E, F, H, L and 16-bit register SP and PC.
2. THE CPU SHALL support 16-bit register pairs AF, BC, DE, HL for combined access.
3. WHEN the emulator starts without a Boot_ROM, THE CPU SHALL initialize all registers to Post_Boot_State values (A=0x01, F=0xB0, BC=0x0013, DE=0x00D8, HL=0x014D, SP=0xFFFE, PC=0x0100).
4. THE F register SHALL only use the upper 4 bits (bits 7-4) for flags Z, N, H, C. The lower 4 bits SHALL always be 0.

### Requirement 3: Memory Bus (MMU)

**User Story:** As a developer, I want the MMU to route reads and writes to the correct hardware component, so that the CPU can access all Game Boy memory regions.

#### Acceptance Criteria

1. WHEN the CPU reads/writes address 0x0000–0x7FFF, THE MMU SHALL route to the cartridge ROM (with MBC bank switching if applicable).
2. WHEN the CPU reads/writes address 0x8000–0x9FFF, THE MMU SHALL route to VRAM.
3. WHEN the CPU reads/writes address 0xA000–0xBFFF, THE MMU SHALL route to cartridge external RAM (if present).
4. WHEN the CPU reads/writes address 0xC000–0xDFFF, THE MMU SHALL route to WRAM.
5. WHEN the CPU reads/writes address 0xE000–0xFDFF, THE MMU SHALL mirror WRAM (echo RAM).
6. WHEN the CPU reads/writes address 0xFE00–0xFE9F, THE MMU SHALL route to OAM.
7. WHEN the CPU reads address 0xFEA0–0xFEFF, THE MMU SHALL return 0x00 (unusable region).
8. WHEN the CPU reads/writes address 0xFF00–0xFF7F, THE MMU SHALL route to the appropriate I/O register (joypad, serial, timer, audio, PPU, DMA, interrupts).
9. WHEN the CPU reads/writes address 0xFF80–0xFFFE, THE MMU SHALL route to HRAM.
10. WHEN the CPU reads/writes address 0xFFFF, THE MMU SHALL route to the IE register.
11. WHEN the CPU writes a value to 0xFF46, THE MMU SHALL initiate an OAM_DMA transfer, copying 160 bytes from source address (written value × 0x100) to OAM.
12. WHEN an OAM_DMA transfer is in progress, THE MMU SHALL restrict CPU access to HRAM only.
13. WHEN the emulator starts without a Boot_ROM, THE MMU SHALL initialize all I/O registers to Post_Boot_State values (LCDC=0x91, BGP=0xFC, STAT=0x85, IF=0xE1, OBP0=0xFF, OBP1=0xFF, and all other I/O registers to their documented post-boot values).

### Requirement 4: PPU Rendering

**User Story:** As a developer, I want the PPU to render the Game Boy display accurately, so that games look correct.

#### Acceptance Criteria

1. THE PPU SHALL render a 160×144 pixel display using 4 shades (white, light gray, dark gray, black).
2. THE PPU SHALL render the Background_Layer by reading tiles from VRAM and scrolling according to SCX and SCY registers.
3. THE PPU SHALL render the Window_Layer on top of the background when enabled (LCDC bit 5), positioned by WX and WY registers.
4. THE PPU SHALL render up to 40 sprites from OAM, supporting 8×8 and 8×16 pixel sizes (LCDC bit 2).
5. THE PPU SHALL limit sprites to 10 per scanline; additional sprites on the same scanline SHALL NOT be rendered.
6. THE PPU SHALL resolve sprite-to-background priority using the OBJ-to-BG priority bit in each sprite's attributes.
7. WHEN two sprites overlap, THE PPU SHALL give priority to the sprite with the lower X coordinate; if equal, the sprite at the lower OAM index.
8. THE PPU SHALL apply palette mapping using registers BGP (0xFF47), OBP0 (0xFF48), and OBP1 (0xFF49).
9. WHEN the PPU is in Mode 3 (pixel transfer), THE PPU SHALL restrict CPU reads from VRAM; reads SHALL return 0xFF.
10. WHEN the PPU is in Mode 2 or Mode 3, THE PPU SHALL restrict CPU reads from OAM; reads SHALL return 0xFF.
11. WHEN LCDC bit 7 is cleared (LCD disabled), THE PPU SHALL stop rendering, reset LY to 0, and enter Mode 0.

### Requirement 5: PPU Timing and LCD

**User Story:** As a developer, I want the PPU to cycle through modes with correct timing, so that games that depend on PPU state work correctly.

#### Acceptance Criteria

1. THE PPU SHALL cycle through 4 modes per scanline: Mode 2 (OAM scan, 80 T-cycles) → Mode 3 (pixel transfer, 172–289 T-cycles depending on sprites and SCX) → Mode 0 (HBlank, remainder of 456 T-cycles).
2. WHEN all 144 scanlines are rendered, THE PPU SHALL enter Mode 1 (VBlank) for 10 additional scanlines (lines 144–153).
3. A complete frame SHALL take exactly 70224 T-cycles (154 scanlines × 456 T-cycles each).
4. THE PPU SHALL update the LY register (0xFF44) with the current scanline number (0–153).
5. WHEN LY equals LYC (0xFF45), THE PPU SHALL set the coincidence flag in STAT and trigger an LCD_STAT interrupt if the LYC coincidence interrupt is enabled.
6. WHEN the PPU transitions to Mode 0, 1, or 2, THE PPU SHALL trigger an LCD_STAT interrupt if the corresponding STAT interrupt source is enabled.
7. WHEN the PPU enters Mode 1 (VBlank), THE PPU SHALL request a VBlank interrupt.

### Requirement 6: Interrupts

**User Story:** As a developer, I want the interrupt system to dispatch interrupts correctly, so that hardware events are handled by game code.

#### Acceptance Criteria

1. THE interrupt controller SHALL support 5 interrupt types in priority order: VBlank (bit 0), LCD_STAT (bit 1), Timer (bit 2), Serial (bit 3), Joypad (bit 4).
2. WHEN IME is enabled and a bit is set in both IF and IE, THE CPU SHALL service the highest-priority pending interrupt.
3. WHEN servicing an interrupt, THE CPU SHALL: disable IME, push PC onto the stack, and jump to the interrupt vector (0x0040 for VBlank, 0x0048 for LCD_STAT, 0x0050 for Timer, 0x0058 for Serial, 0x0060 for Joypad).
4. WHEN servicing an interrupt, THE CPU SHALL clear the corresponding bit in IF.
5. WHEN servicing an interrupt, THE CPU SHALL consume 20 T-cycles (5 machine cycles).

### Requirement 7: Timers

**User Story:** As a developer, I want the timer system to count accurately, so that games using timers for delays and events work correctly.

#### Acceptance Criteria

1. THE DIV register (0xFF04) SHALL increment at 16384 Hz (every 256 T-cycles).
2. WHEN any value is written to DIV, THE timer SHALL reset DIV to 0.
3. WHEN the timer is enabled (TAC bit 2), THE TIMA register (0xFF05) SHALL increment at the rate selected by TAC bits 0-1 (4096 Hz, 262144 Hz, 65536 Hz, or 16384 Hz).
4. WHEN TIMA overflows (exceeds 0xFF), THE timer SHALL reload TIMA with the value in TMA (0xFF06) and request a Timer interrupt.

### Requirement 8: Joypad Input

**User Story:** As a developer, I want joypad input to work correctly, so that games can read button presses.

#### Acceptance Criteria

1. THE joypad SHALL support 8 buttons: D-pad (Up, Down, Left, Right) and action buttons (A, B, Start, Select).
2. WHEN the game selects D-pad buttons (P14, bit 4 of 0xFF00 low), THE joypad register SHALL return the state of Up, Down, Left, Right in bits 0-3 (0 = pressed).
3. WHEN the game selects action buttons (P15, bit 5 of 0xFF00 low), THE joypad register SHALL return the state of A, B, Select, Start in bits 0-3 (0 = pressed).
4. WHEN a button transitions from released to pressed, THE joypad SHALL request a Joypad interrupt.

### Requirement 9: Serial Port

**User Story:** As a developer, I want a serial port stub, so that Blargg_Tests can output results for verification.

#### Acceptance Criteria

1. WHEN the CPU writes to the serial data register (0xFF01), THE serial port SHALL store the byte.
2. WHEN the CPU writes to the serial control register (0xFF02) with bit 7 set (transfer start) and bit 0 set (internal clock), THE serial port SHALL capture the byte from 0xFF01 as output.
3. THE serial port SHALL accumulate captured bytes into a string buffer accessible for test verification.

### Requirement 10: Cartridge and MBC

**User Story:** As a developer, I want the emulator to load cartridges and handle bank switching, so that games larger than 32 KB work correctly.

#### Acceptance Criteria

1. WHEN a ROM file is loaded, THE cartridge SHALL parse the header (0x0100–0x014F) to determine title, MBC type, ROM size, and RAM size.
2. WHEN the cartridge has no MBC (ROM only), THE cartridge SHALL map the full 32 KB ROM directly to 0x0000–0x7FFF.
3. WHEN the cartridge uses MBC1, THE cartridge SHALL support ROM bank switching (up to 2 MB ROM) and RAM bank switching (up to 32 KB RAM) via writes to 0x0000–0x7FFF.
4. WHEN the cartridge uses MBC3, THE cartridge SHALL support ROM bank switching, RAM bank switching, and RTC register access.
5. WHEN the cartridge has battery-backed RAM, THE emulator SHALL save cartridge RAM to a `.sav` file on exit and load it on startup.
6. IF the ROM header specifies an unsupported MBC type, THE emulator SHALL display an error message and refuse to load.

### Requirement 11: Audio

**User Story:** As a developer, I want the APU to generate sound, so that games have audio output.

#### Acceptance Criteria

1. THE APU SHALL generate audio from 4 channels: Channel 1 (pulse with sweep), Channel 2 (pulse), Channel 3 (wave), Channel 4 (noise).
2. THE APU SHALL mix all enabled channels and output a stereo audio stream.
3. THE APU SHALL respond to NR10–NR52 register writes to control channel parameters (frequency, volume, envelope, duty cycle, sweep).
4. WHEN the master audio enable (NR52 bit 7) is off, THE APU SHALL silence all output and ignore writes to NR10–NR51.

### Requirement 12: Platform Rendering

**User Story:** As a developer, I want the emulator to display the Game Boy screen in a desktop window, so that I can see the output.

#### Acceptance Criteria

1. THE renderer SHALL display the 160×144 pixel framebuffer in an SDL2 window, scaled to a usable size.
2. THE renderer SHALL update the display once per frame (after VBlank).
3. THE renderer SHALL map the 4 Game Boy shades to appropriate grayscale colors.

### Requirement 13: Platform Input

**User Story:** As a developer, I want keyboard keys mapped to Game Boy buttons, so that I can play games.

#### Acceptance Criteria

1. THE input handler SHALL map keyboard keys to the 8 Game Boy buttons.
2. WHEN a mapped key is pressed or released, THE input handler SHALL update the joypad state immediately.
3. WHEN the SDL2 window close event is received, THE emulator SHALL shut down cleanly.

### Requirement 14: Platform Audio Output

**User Story:** As a developer, I want the APU output to play through the speakers, so that I can hear game audio.

#### Acceptance Criteria

1. THE audio output SHALL stream the APU's audio buffer to SDL2 using QueueAudio.
2. THE audio output SHALL use a sample rate of 44100 Hz.

### Requirement 15: Boot ROM Support

**User Story:** As a developer, I want optional Boot_ROM support, so that I can see the Nintendo logo scroll animation.

#### Acceptance Criteria

1. IF a Boot_ROM file is provided, THE MMU SHALL map it to 0x0000–0x00FF on startup, overlaying the cartridge ROM.
2. WHEN the Boot_ROM writes 0x01 to 0xFF50, THE MMU SHALL unmap the Boot_ROM and expose the cartridge ROM at 0x0000–0x00FF.
3. IF no Boot_ROM file is provided, THE emulator SHALL initialize to Post_Boot_State and begin execution at PC=0x0100.

### Requirement 16: Test ROM Validation

**User Story:** As a developer, I want to validate the emulator against test ROM suites, so that I can verify correctness.

#### Acceptance Criteria

1. THE emulator SHALL pass all 11 individual tests in Blargg's cpu_instrs test ROM.
2. THE emulator SHALL produce correct Serial_Port output matching expected Blargg_Tests results.
3. THE emulator SHALL boot and display the Nintendo logo correctly (with or without Boot_ROM).
4. THE emulator SHALL run Tetris to a playable state with correct graphics, input, and timing.
5. THE emulator SHALL run Pokémon Red to a playable state with correct graphics, input, audio, and save functionality.
