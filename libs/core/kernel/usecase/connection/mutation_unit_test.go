package connection

import (
	"context"
	"errors"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/connection"
	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
)

func TestCheckAddressSkipsAbsentOrNonStringAddress(t *testing.T) {
	declared := manifest.ConnectionType{
		Fields: []manifest.ConnectionField{
			{Key: "apiKey", Title: "API Key", Type: secretFieldType, IsRequired: true},
			{Key: "host", Type: manifest.ConnectionFieldString, IsRequired: true},
		},
	}
	if err := checkAddress(declared, map[string]any{}, false); err != nil {
		t.Fatalf("no address field = %v", err)
	}
	addrType := manifest.ConnectionType{
		Fields: []manifest.ConnectionField{{Key: "url", Type: manifest.ConnectionFieldString, IsAddress: true}},
	}
	if err := checkAddress(addrType, map[string]any{"url": ""}, false); err != nil {
		t.Fatalf("empty address = %v", err)
	}
	if err := checkAddress(addrType, map[string]any{"url": 123}, false); err != nil {
		t.Fatalf("non-string address = %v", err)
	}
}

/* ------------------------------ row_options.go ----------------------------- */

func TestRowOptionsHelpers(t *testing.T) {
	boom := errors.New("boom")

	var nilOpts *Options
	nilOpts.RefreshRunning("c1")

	ctx := t.Context()
	if err := getFailure(ctx, connection.FailureReasonRateLimited); !errors.Is(err, ErrProviderUnavailable) {
		t.Fatalf("getFailure = %v", err)
	}
	cancelCtx, cancel := context.WithCancel(ctx)
	cancel()
	if err := getFailure(cancelCtx, connection.FailureReasonRateLimited); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled getFailure = %v", err)
	}
	if got := readReason(&connection.TryNextError{Reason: connection.FailureReasonRateLimited}); got != connection.FailureReasonRateLimited {
		t.Fatalf("readReason(TryNext) = %q", got)
	}
	if got := readReason(&connection.StopError{Reason: connection.FailureReasonRejectedKey}); got != connection.FailureReasonRejectedKey {
		t.Fatalf("readReason(Stop) = %q", got)
	}
	if got := readReason(boom); got != connection.FailureReasonUnavailable {
		t.Fatalf("readReason(other) = %q", got)
	}
}
