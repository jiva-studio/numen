package codexcli

import (
	"context"
	"testing"
	"time"
)

func TestAskCodexModelsDeadlineWithOpenOutput(t *testing.T) {
	script := writeScript(t, "codex", "setsid sleep 20 &\nwait\n")
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	ended := make(chan error, 1)

	go func() {
		_, err := askCodexModels(ctx, []string{script})
		ended <- err
	}()

	select {
	case err := <-ended:
		if err == nil {
			t.Error("a listing that was cut off reported no error")
		}
	case <-time.After(10 * time.Second):
		t.Error("the listing did not end at its deadline")
	}
}
