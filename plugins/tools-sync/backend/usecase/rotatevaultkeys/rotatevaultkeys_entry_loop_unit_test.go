package rotatevaultkeys

import (
	"bytes"
	"context"
	"encoding/hex"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/health"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/vaultlink"
)

func TestNewEntry_HandlesEmptyCatalogHistory(t *testing.T) {
	t.Parallel()
	f := newRotateFixture(t, 1)
	u := NewRotateVaultKeys(f.deps())

	entry, err := u.newEntry(t.Context(), nil, f.remoteID, vaultlink.CatalogBody{LocalID: "v1", Name: "Notes", Key: f.key0}, f.identity.identity)

	if err != nil {
		t.Fatal(err)
	}
	if entry.Version != 1 || entry.PrevHash != nil {
		t.Errorf("entry = version %d prevHash %x, want version 1 and nil prevHash", entry.Version, entry.PrevHash)
	}
}

func TestLoop_BackoffCapsAtLongestWaitAndResetsOnSuccess(t *testing.T) {
	t.Parallel()
	f := newRotateFixture(t, 1)
	failErr := errors.New("temporary failure")
	f.chain.getErr = failErr
	h := &fakeHealth{}
	stopErr := errors.New("stop loop")
	clock := &fakeClock{
		now: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
		onNth: func(call int, _ time.Duration) error {
			switch call {
			case 7:
				f.chain.getErr = nil
			case 9:
				return stopErr
			}
			return nil
		},
	}

	loop := NewLoop(LoopDeps{Deps: f.deps(), Health: h}, clock)
	err := loop.Execute(t.Context())

	if !errors.Is(err, stopErr) {
		t.Fatalf("err = %v, want %v", err, stopErr)
	}
	wantWaits := []time.Duration{
		10 * time.Second,
		20 * time.Second,
		40 * time.Second,
		80 * time.Second,
		160 * time.Second,
		5 * time.Minute,
		5 * time.Minute,
		10 * time.Second,
		10 * time.Second,
	}
	if len(clock.waits) != len(wantWaits) {
		t.Fatalf("waits = %v, want %v", clock.waits, wantWaits)
	}
	for i := range wantWaits {
		if clock.waits[i] != wantWaits[i] {
			t.Errorf("wait[%d] = %v, want %v", i, clock.waits[i], wantWaits[i])
		}
	}
	if len(h.reported) != 7 {
		t.Errorf("reported count = %d, want 7", len(h.reported))
	}
	if len(h.cleared) != 1 || h.cleared[0] != failedKey {
		t.Errorf("cleared = %v, want [%s] once", h.cleared, failedKey)
	}
}

func TestLoop_ReportHandlesIgnoredErrorsTruncationAndHealthFailures(t *testing.T) {
	t.Parallel()

	t.Run("ignores ErrNoIdentity ErrUnreachable and canceled context", func(t *testing.T) {
		t.Parallel()
		f := newRotateFixture(t, 1)
		h := &fakeHealth{}
		loop := NewLoop(LoopDeps{Deps: f.deps(), Health: h}, &fakeClock{})

		loop.report(t.Context(), session.ErrNoIdentity)
		loop.report(t.Context(), session.ErrUnreachable)

		canceled, cancel := context.WithCancel(t.Context())
		cancel()
		loop.report(canceled, errors.New("after cancel"))

		if len(h.reported) != 0 {
			t.Errorf("reported = %+v, want none", h.reported)
		}
	})

	t.Run("truncates detail longer than maxDetail runes", func(t *testing.T) {
		t.Parallel()
		f := newRotateFixture(t, 1)
		h := &fakeHealth{}
		loop := NewLoop(LoopDeps{Deps: f.deps(), Health: h}, &fakeClock{})
		longText := strings.Repeat("ж", maxDetail+15)

		loop.report(t.Context(), errors.New(longText))

		if len(h.reported) != 1 {
			t.Fatalf("reported = %d, want 1", len(h.reported))
		}
		item := h.reported[0]
		if item.Key != failedKey || item.Severity != health.Warning || item.Text != failedText {
			t.Errorf("item = %+v, want key=%s severity=Warning text=%s", item, failedKey, failedText)
		}
		if got := len([]rune(item.Detail)); got != maxDetail {
			t.Errorf("detail rune count = %d, want %d", got, maxDetail)
		}
	})

	t.Run("retries clear until health accepts it", func(t *testing.T) {
		t.Parallel()
		f := newRotateFixture(t, 1)
		h := &fakeHealth{clearErr: errors.New("host busy")}
		loop := NewLoop(LoopDeps{Deps: f.deps(), Health: h}, &fakeClock{})

		loop.report(t.Context(), nil)
		if loop.isClean {
			t.Fatal("isClean = true after failed clear, want false")
		}
		h.clearErr = nil
		loop.report(t.Context(), nil)
		loop.report(t.Context(), nil)

		if len(h.cleared) != 1 {
			t.Errorf("cleared = %d, want 1 after initial clear succeeds", len(h.cleared))
		}
	})

	t.Run("keeps isFailed false when report fails", func(t *testing.T) {
		t.Parallel()
		f := newRotateFixture(t, 1)
		h := &fakeHealth{reportErr: errors.New("host busy")}
		loop := NewLoop(LoopDeps{Deps: f.deps(), Health: h}, &fakeClock{})

		loop.report(t.Context(), errors.New("rotation error"))

		if loop.isFailed {
			t.Error("isFailed = true after failed report, want false")
		}
	})
}

func TestExecute_SkipsAReceivedShareWithoutServerCalls(t *testing.T) {
	t.Parallel()
	f := newRotateFixture(t, 2)
	f.host.vaults = []domain.Vault{{ID: "received", Name: "Food"}}
	f.links.links["received"] = vaultlink.Link{
		RemoteVaultID: hex.EncodeToString(bytes.Repeat([]byte{0x55}, 16)),
		Kind:          vaultlink.KindReceived,
		Received:      &vaultlink.ShareRecord{ShareRootID: hex.EncodeToString(bytes.Repeat([]byte{0x66}, 16)), Name: "Food"},
	}

	rotated, err := NewRotateVaultKeys(f.deps()).Execute(t.Context())

	if err != nil || rotated != 0 {
		t.Fatalf("got (%d, %v), want (0, nil)", rotated, err)
	}
	if f.catalog.getCalls != 0 || f.chain.calls != 0 {
		t.Errorf("catalog reads = %d, chain reads = %d, want none for a share only its owner can rotate", f.catalog.getCalls, f.chain.calls)
	}
}
