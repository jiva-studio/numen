package identity_test

import (
	"context"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/identity"
)

const watchLimit = 5 * time.Second

type identityWatch struct {
	changes chan struct{}
	done    chan error
	stop    context.CancelFunc
}

func startWatch(t *testing.T, watch *identity.WatchIdentity) identityWatch {
	t.Helper()
	ctx, stop := context.WithCancel(t.Context())
	w := identityWatch{changes: make(chan struct{}, 8), done: make(chan error, 1), stop: stop}
	go func() {
		w.done <- watch.Execute(ctx, func() error {
			w.changes <- struct{}{}
			return nil
		})
	}()
	w.expectChange(t, "when the watch starts")
	return w
}

func (w identityWatch) expectChange(t *testing.T, when string) {
	t.Helper()
	select {
	case <-w.changes:
	case <-time.After(watchLimit):
		t.Fatalf("WatchIdentity() made no call %s", when)
	}
}

func (w identityWatch) expectNoChange(t *testing.T, when string) {
	t.Helper()
	select {
	case <-w.changes:
		t.Fatalf("WatchIdentity() made a call %s", when)
	default:
	}
}

func (w identityWatch) end(t *testing.T) {
	t.Helper()
	w.stop()
	select {
	case err := <-w.done:
		if err != nil {
			t.Fatalf("WatchIdentity() = %v, want nil once its context ends", err)
		}
	case <-time.After(watchLimit):
		t.Fatal("WatchIdentity() did not return once its context ended")
	}
}

func newWatchedDevice() *storedDevice {
	device := newStoredDevice("Laptop", testsupport.NewClockAt(getNow()))
	device.deps = device.deps.WithProgress(identity.NewProgress())
	return device
}

func TestWatchIdentity_CallsAfterTheAdoptionOfANewerChain(t *testing.T) {
	t.Parallel()
	device := newWatchedDevice()
	device.createAccount(t)
	w := startWatch(t, identity.NewWatchIdentity(device.deps))
	w.expectNoChange(t, "before the identity changed")

	rotated := rotateWithRecoveryWords(t, device.readChain(t))
	if err := adoptChain(t.Context(), device.stored(), rotated.Bytes()); err != nil {
		t.Fatal(err)
	}

	w.expectChange(t, "after a newer chain was adopted")
	w.end(t)
}

func TestWatchIdentity_CallsAfterTheDeleteOfTheIdentity(t *testing.T) {
	t.Parallel()
	device := newWatchedDevice()
	device.createAccount(t)
	w := startWatch(t, identity.NewWatchIdentity(device.deps))

	if err := device.remove().Execute(t.Context()); err != nil {
		t.Fatal(err)
	}

	w.expectChange(t, "after the identity was deleted")
	w.end(t)
}
