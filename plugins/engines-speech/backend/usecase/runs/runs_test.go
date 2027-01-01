package runs_test

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"

	"github.com/jiva-studio/numen/plugins/engines-speech/backend/usecase/runs"
)

func TestAClaimLastsUntilReleaseAndTheRunUntilEnd(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		registry := runs.New()
		claimed, err := registry.Claim("Lectures", "lesson.wav")
		if !claimed || err != nil {
			t.Fatalf("first claim: %v, %v", claimed, err)
		}
		if claimed, err := registry.Claim("Lectures", "lesson.wav"); claimed || err != nil {
			t.Fatalf("repeated claim: %v, %v", claimed, err)
		}
		if !registry.IsRunning("Lectures", "lesson.wav") || registry.IsRunning("Practice", "lesson.wav") {
			t.Fatal("the claim must belong to the recording in Lectures")
		}
		registry.Release("Lectures", "lesson.wav")
		if registry.IsRunning("Lectures", "lesson.wav") {
			t.Fatal("the recording is still claimed")
		}

		ctx, cancel := registry.CancelOnClose(t.Context())
		defer cancel()
		closed := make(chan struct{})
		go func() {
			registry.Close()
			close(closed)
		}()
		synctest.Wait()
		if !errors.Is(ctx.Err(), context.Canceled) {
			t.Errorf("context after close: %v", ctx.Err())
		}
		select {
		case <-closed:
			t.Error("the registry closed before the run ended")
		default:
		}
		registry.End()
		synctest.Wait()
		select {
		case <-closed:
		default:
			t.Fatal("the registry still waits after the run ended")
		}
		if claimed, err := registry.Claim("Lectures", "lesson.wav"); claimed || err == nil {
			t.Fatalf("claim after close: %v, %v", claimed, err)
		}
	})
}

func TestUnlockingTheTranscriptLetsTheWaitingWriterProceed(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		registry := runs.New()
		unlock, err := registry.LockContent(t.Context(), "Lectures", "recording", func() {
			t.Error("the first writer waited")
		})
		if err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		waited := make(chan error, 1)
		var notifications int
		go func() {
			release, err := registry.LockContent(ctx, "Lectures", "recording", func() { notifications++ })
			if err == nil {
				release()
			}
			waited <- err
		}()
		synctest.Wait()
		if notifications != 1 || len(waited) != 0 {
			t.Errorf("notifications while held: %d, finished writers: %d", notifications, len(waited))
		}
		unlock()
		synctest.Wait()
		select {
		case err := <-waited:
			if err != nil {
				t.Errorf("second writer: %v", err)
			}
		default:
			t.Fatal("the second writer still waits after unlock")
		}
	})
}

func TestAWriterCanCancelItsWaitWithoutUnlockingTheTranscript(t *testing.T) {
	registry := runs.New()
	unlock, err := registry.LockContent(t.Context(), "Lectures", "recording", func() {})
	if err != nil {
		t.Fatal(err)
	}
	defer unlock()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if release, err := registry.LockContent(ctx, "Lectures", "recording", func() {}); release != nil || !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled writer: %v, %v", release != nil, err)
	}
	if release, err := registry.LockContent(ctx, "Practice", "recording", func() {}); err != nil {
		t.Fatalf("writer in a second vault: %v", err)
	} else {
		release()
	}
}
