package restore

import (
	"slices"
	"testing"
)

func TestHold_KeepsTheChangeBeforeTheLowestHeld(t *testing.T) {
	p := NewProgress()
	p.Hold(10)
	if !p.isHeld || p.holdSeq != 9 {
		t.Fatalf("after Hold(10): (%v, %d), want (true, 9)", p.isHeld, p.holdSeq)
	}
	p.Hold(15)
	if p.holdSeq != 9 {
		t.Errorf("after Hold(15): %d, want 9", p.holdSeq)
	}
	p.Hold(4)
	if p.holdSeq != 3 {
		t.Errorf("after Hold(4): %d, want 3", p.holdSeq)
	}
}

func TestGetPosition_StopsBeforeTheFirstHeldChange(t *testing.T) {
	p := NewProgress()
	p.Advance(30)
	if got := p.GetPosition(); got != 30 {
		t.Errorf("position without a hold = %d, want 30", got)
	}
	p.Hold(20)
	if got := p.GetPosition(); got != 19 {
		t.Errorf("position held at 20 = %d, want 19", got)
	}
	p.Advance(10)
	if got := p.GetPosition(); got != 10 {
		t.Errorf("position before the hold = %d, want 10", got)
	}
}

func TestAddConflict_ReportsAFileOnceAndStopsThePositionBeforeIt(t *testing.T) {
	p := NewProgress()
	p.AddConflict("c.md", 10)
	p.AddConflict("c.md", 5)
	if !slices.Equal(p.GetResult().Conflicts, []string{"c.md"}) || p.holdSeq != 4 {
		t.Errorf("conflicts=%v holdSeq=%d", p.GetResult().Conflicts, p.holdSeq)
	}
}
