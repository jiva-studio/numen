package codexcli

import (
	"context"
	"testing"
	"time"
)

func TestTheListingEndsAtItsDeadlineWhileAnotherProcessHoldsTheOutput(t *testing.T) {
	script := writeScript(t, "codex", "setsid sleep 20 &\nwait\n")
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	started := time.Now()

	_, err := askCodexModels(ctx, []string{script})

	if err == nil {
		t.Error("a listing that was cut off reported no error")
	}
	if elapsed := time.Since(started); elapsed > 10*time.Second {
		t.Errorf("the listing ended after %v, want about 1 s", elapsed)
	}
}
