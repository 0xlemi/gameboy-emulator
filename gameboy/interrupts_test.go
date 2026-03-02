package gameboy

import "testing"

func TestInterruptRequest(t *testing.T) {
	ic := NewInterruptController()
	ic.Request(IntVBlank)
	if ic.IF != IntVBlank {
		t.Errorf("IF = 0x%02X, want 0x%02X", ic.IF, IntVBlank)
	}
	ic.Request(IntTimer)
	if ic.IF != IntVBlank|IntTimer {
		t.Errorf("IF = 0x%02X, want 0x%02X", ic.IF, IntVBlank|IntTimer)
	}
}

func TestInterruptPending(t *testing.T) {
	ic := NewInterruptController()
	ic.IF = IntVBlank | IntTimer | IntJoypad
	ic.IE = IntTimer | IntJoypad

	got := ic.Pending()
	want := IntTimer | IntJoypad
	if got != want {
		t.Errorf("Pending() = 0x%02X, want 0x%02X", got, want)
	}
}

func TestInterruptPendingNone(t *testing.T) {
	ic := NewInterruptController()
	ic.IF = IntVBlank
	ic.IE = IntTimer
	if ic.Pending() != 0 {
		t.Errorf("Pending() = 0x%02X, want 0", ic.Pending())
	}
}

func TestAcknowledgeHighestPriority(t *testing.T) {
	ic := NewInterruptController()
	ic.IF = IntTimer | IntVBlank | IntJoypad
	ic.IE = IntTimer | IntVBlank | IntJoypad

	// VBlank is highest priority (bit 0)
	vec, ok := ic.AcknowledgeHighest()
	if !ok || vec != 0x0040 {
		t.Errorf("AcknowledgeHighest() = (0x%04X, %v), want (0x0040, true)", vec, ok)
	}
	if ic.IF&IntVBlank != 0 {
		t.Error("VBlank bit should be cleared in IF")
	}

	// Timer is next (bit 2)
	vec, ok = ic.AcknowledgeHighest()
	if !ok || vec != 0x0050 {
		t.Errorf("AcknowledgeHighest() = (0x%04X, %v), want (0x0050, true)", vec, ok)
	}

	// Joypad is last (bit 4)
	vec, ok = ic.AcknowledgeHighest()
	if !ok || vec != 0x0060 {
		t.Errorf("AcknowledgeHighest() = (0x%04X, %v), want (0x0060, true)", vec, ok)
	}
}

func TestAcknowledgeHighestNoPending(t *testing.T) {
	ic := NewInterruptController()
	_, ok := ic.AcknowledgeHighest()
	if ok {
		t.Error("AcknowledgeHighest() should return ok=false with no pending interrupts")
	}
}

func TestAcknowledgeHighestClearsOnlyOne(t *testing.T) {
	ic := NewInterruptController()
	ic.IF = IntLCDSTAT | IntSerial
	ic.IE = IntLCDSTAT | IntSerial

	ic.AcknowledgeHighest()
	// LCD STAT (bit 1) cleared, Serial (bit 3) remains
	if ic.IF != IntSerial {
		t.Errorf("IF = 0x%02X, want 0x%02X", ic.IF, IntSerial)
	}
}

func TestInterruptVectors(t *testing.T) {
	tests := []struct {
		flag   uint8
		vector uint16
	}{
		{IntVBlank, 0x0040},
		{IntLCDSTAT, 0x0048},
		{IntTimer, 0x0050},
		{IntSerial, 0x0058},
		{IntJoypad, 0x0060},
	}
	for _, tt := range tests {
		ic := NewInterruptController()
		ic.IF = tt.flag
		ic.IE = tt.flag
		vec, ok := ic.AcknowledgeHighest()
		if !ok || vec != tt.vector {
			t.Errorf("flag 0x%02X: got (0x%04X, %v), want (0x%04X, true)", tt.flag, vec, ok, tt.vector)
		}
	}
}
