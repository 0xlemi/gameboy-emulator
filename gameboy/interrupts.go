package gameboy

// Interrupt flag constants
const (
	IntVBlank  uint8 = 1 << 0
	IntLCDSTAT uint8 = 1 << 1
	IntTimer   uint8 = 1 << 2
	IntSerial  uint8 = 1 << 3
	IntJoypad  uint8 = 1 << 4
)

// Interrupt vector addresses
var interruptVectors = [5]uint16{0x0040, 0x0048, 0x0050, 0x0058, 0x0060}

// InterruptController manages the IF and IE registers and interrupt dispatch.
type InterruptController struct {
	IF uint8 // 0xFF0F — interrupt flags (requested)
	IE uint8 // 0xFFFF — interrupt enable
}

func NewInterruptController() *InterruptController {
	return &InterruptController{}
}

// Request sets a bit in IF to request an interrupt.
func (ic *InterruptController) Request(flag uint8) {
	ic.IF |= flag
}

// Pending returns the set of interrupts that are both requested and enabled.
func (ic *InterruptController) Pending() uint8 {
	return ic.IF & ic.IE
}

// AcknowledgeHighest clears the highest-priority pending interrupt bit in IF
// and returns its vector address. Returns ok=false if no interrupt is pending.
func (ic *InterruptController) AcknowledgeHighest() (vector uint16, ok bool) {
	pending := ic.IF & ic.IE
	if pending == 0 {
		return 0, false
	}
	for i := 0; i < 5; i++ {
		bit := uint8(1 << i)
		if pending&bit != 0 {
			ic.IF &^= bit
			return interruptVectors[i], true
		}
	}
	return 0, false
}
