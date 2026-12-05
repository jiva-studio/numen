package acp

import "testing"

func TestStopReasonIsCanceled(t *testing.T) {
	if !StopReason("canceled").IsCanceled() {
		t.Fatal("canceled must report IsCanceled")
	}
	if !StopReason("cancel_requested").IsCanceled() {
		t.Fatal("cancel_requested must report IsCanceled")
	}
	if StopEndTurn.IsCanceled() {
		t.Fatal("end_turn must not report IsCanceled")
	}
}

