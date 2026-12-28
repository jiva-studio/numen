package failure

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/health"
	domain "github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/session"
)

// fakeHealth records the items and the keys it is given, and fails with the errors set.
type fakeHealth struct {
	reportErr error
	clearErr  map[string]error
	reported  []health.Item
	cleared   []string
}

func (f *fakeHealth) Report(_ context.Context, item health.Item) error {
	f.reported = append(f.reported, item)
	return f.reportErr
}

func (f *fakeHealth) Clear(_ context.Context, key string) error {
	f.cleared = append(f.cleared, key)
	return f.clearErr[key]
}

// longestJitter picks the whole limit, so a wait is the full backoff.
type longestJitter struct{}

func (longestJitter) Pick(limit time.Duration) time.Duration { return limit }

func newFailures() (*Failures, *fakeHealth) {
	reports := &fakeHealth{clearErr: map[string]error{}}
	return NewFailures(Deps{Health: reports, Jitter: longestJitter{}, Report: func(context.Context, error) {}}), reports
}

func TestRecord_ReportsTheItemOfTheCause(t *testing.T) {
	tests := []struct {
		name         string
		cause        error
		isAdopted    bool
		wantKey      string
		wantText     string
		wantSeverity health.Severity
	}{
		{name: "update required", cause: fmt.Errorf("wrap: %w", domain.ErrUpdateRequired), wantKey: "update-required", wantText: "Update Numen", wantSeverity: health.Error},
		{
			name: "server unreachable", cause: fmt.Errorf("wrap: %w", domain.ErrUnreachable),
			wantKey: "server-unreachable", wantText: "Could not reach the sync server", wantSeverity: health.Warning,
		},
		{name: "unauthenticated", cause: domain.ErrUnauthenticated, wantKey: "sign-in-failed", wantText: "Could not sign in", wantSeverity: health.Error},
		{
			name: "key store", cause: fmt.Errorf("wrap: %w", domain.ErrKeyStore),
			wantKey: "key-store-failed", wantText: "Could not read this device's identity. Check the system keychain.", wantSeverity: health.Error,
		},
		{name: "any other error", cause: errors.New("unexpected"), wantKey: "sign-in-failed", wantText: "Could not sign in", wantSeverity: health.Error},
		{
			name: "revoked, with the chain adopted", cause: domain.DeviceRevokedError{Chain: []byte("chain")}, isAdopted: true,
			wantKey: "device-revoked", wantText: "This device was revoked", wantSeverity: health.Error,
		},
		{name: "revoked, with no chain adopted", cause: domain.DeviceRevokedError{}, wantKey: "sign-in-failed", wantText: "Could not sign in", wantSeverity: health.Error},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			failures, reports := newFailures()

			wait := failures.Record(t.Context(), tt.cause, tt.isAdopted)

			if wait != 30*time.Second {
				t.Errorf("wait = %v, want 30s", wait)
			}
			if want := []health.Item{{Key: tt.wantKey, Text: tt.wantText, Severity: tt.wantSeverity}}; !reflect.DeepEqual(reports.reported, want) {
				t.Errorf("reported = %+v, want %+v", reports.reported, want)
			}
		})
	}
}

func TestRecord_ReportsNothingWithoutAnIdentity(t *testing.T) {
	failures, reports := newFailures()

	wait := failures.Record(t.Context(), fmt.Errorf("wrap: %w", domain.ErrNoIdentity), false)

	if wait != 5*time.Second || len(reports.reported) != 0 {
		t.Errorf("wait = %v with %+v reported, want 5s and nothing", wait, reports.reported)
	}
}

func TestRecord_ClearsTheItemOnceTheDeviceHasNoIdentity(t *testing.T) {
	failures, reports := newFailures()
	failures.Record(t.Context(), domain.ErrUnreachable, false)
	reports.cleared = nil

	failures.Record(t.Context(), domain.ErrNoIdentity, false)

	if len(reports.reported) != 1 || !slices.Equal(reports.cleared, []string{"server-unreachable"}) {
		t.Errorf("reported = %+v, cleared = %v, want server-unreachable cleared and nothing else reported", reports.reported, reports.cleared)
	}
}

func TestRecord_ReportsAnItemOnceUntilTheCauseChanges(t *testing.T) {
	failures, reports := newFailures()
	failures.Record(t.Context(), domain.ErrUnreachable, false)
	failures.Record(t.Context(), domain.ErrUnreachable, false)
	if len(reports.reported) != 1 {
		t.Fatalf("reported = %+v, want one item for the same cause", reports.reported)
	}
	reports.cleared = nil

	failures.Record(t.Context(), domain.ErrUpdateRequired, false)

	if !slices.Equal(reports.cleared, []string{"server-unreachable"}) {
		t.Errorf("cleared = %v, want server-unreachable", reports.cleared)
	}
	if len(reports.reported) != 2 || reports.reported[1].Key != "update-required" {
		t.Errorf("reported = %+v, want update-required second", reports.reported)
	}
}

func TestRecord_ReportsNoItemWhileTheOneBeforeStays(t *testing.T) {
	failures, reports := newFailures()
	failures.Record(t.Context(), domain.ErrUnreachable, false)
	reports.clearErr["server-unreachable"] = errors.New("clear failed")

	failures.Record(t.Context(), domain.ErrUpdateRequired, false)

	if len(reports.reported) != 1 {
		t.Errorf("reported = %+v, want only the item that could not be cleared", reports.reported)
	}
}

func TestRecord_ReportsAnItemAgainAfterTheHostFailed(t *testing.T) {
	failures, reports := newFailures()
	reports.reportErr = errors.New("report failed")
	failures.Record(t.Context(), domain.ErrUnreachable, false)
	reports.reportErr = nil

	failures.Record(t.Context(), domain.ErrUnreachable, false)

	if len(reports.reported) != 2 {
		t.Errorf("reported = %+v, want the item twice", reports.reported)
	}
}

func TestClear_ClearsTheItemsOfAnEarlierRunOnce(t *testing.T) {
	failures, reports := newFailures()
	reports.clearErr["update-required"] = errors.New("host busy")
	failures.Clear(t.Context())
	clear(reports.clearErr)
	reports.cleared = nil

	failures.Clear(t.Context())

	want := []string{"server-unreachable", "update-required", "device-revoked", "sign-in-failed", "rate-limited", "key-store-failed"}
	if !slices.Equal(reports.cleared, want) {
		t.Errorf("cleared after a failure = %v, want %v", reports.cleared, want)
	}

	reports.cleared = nil
	failures.Clear(t.Context())
	if len(reports.cleared) != 0 {
		t.Errorf("cleared again = %v, want none", reports.cleared)
	}
}
