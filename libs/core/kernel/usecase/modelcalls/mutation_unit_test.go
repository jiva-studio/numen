package modelcalls

import (
	"errors"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/connection"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/modelcall"
)

func TestCallRowsOrderAndFailureDecision(t *testing.T) {
	rows := []connection.Row{
		{ConnectionID: "c1", Options: map[string]string{"m": "a"}},
		{ConnectionID: "c2", Options: map[string]string{"m": "b"}},
	}

	// nil preferred returns rows unchanged.
	if got := putPreferredFirst(rows, nil); len(got) != 2 || got[0].ConnectionID != "c1" {
		t.Fatalf("nil preferred = %+v", got)
	}
	// missing non-exclusive returns rows unchanged.
	if got := putPreferredFirst(rows, &modelcall.PreferredRow{ConnectionID: "c9"}); len(got) != 2 || got[0].ConnectionID != "c1" {
		t.Fatalf("missing non-exclusive = %+v", got)
	}
	// missing exclusive returns nil.
	if got := putPreferredFirst(rows, &modelcall.PreferredRow{ConnectionID: "c9", IsExclusive: true}); got != nil {
		t.Fatalf("missing exclusive = %+v, want nil", got)
	}
	// found exclusive returns single row with cloned options (non-nil even if preferred.Options is nil).
	got := putPreferredFirst(rows, &modelcall.PreferredRow{ConnectionID: "c2", IsExclusive: true})
	if len(got) != 1 || got[0].ConnectionID != "c2" || got[0].Options == nil {
		t.Fatalf("found exclusive = %+v", got)
	}
	// found non-exclusive moves preferred first and keeps remaining order.
	got = putPreferredFirst(rows, &modelcall.PreferredRow{ConnectionID: "c2", Options: map[string]string{"m": "x"}})
	if len(got) != 2 || got[0].ConnectionID != "c2" || got[0].Options["m"] != "x" || got[1].ConnectionID != "c1" {
		t.Fatalf("found non-exclusive = %+v", got)
	}

	// decideFailure covers every error branch.
	resolved := connection.Resolution{Name: "ConnA"}
	boom := errors.New("boom")

	if v := decideFailure(resolved, &consumerError{err: boom}); !errors.Is(v.err, boom) {
		t.Fatalf("consumerError = %+v", v)
	}
	if v := decideFailure(resolved, errQueueTimeout); !v.isSkipped || v.skip.Reason != "busy" {
		t.Fatalf("errQueueTimeout = %+v", v)
	}
	if v := decideFailure(resolved, &openError{err: boom}); !v.isSkipped || v.skip.Code != connection.FailureReasonUnavailable {
		t.Fatalf("openError = %+v", v)
	}
	if v := decideFailure(resolved, connection.ErrSecretMissing); !v.isSkipped || v.skip.Reason != "key missing" {
		t.Fatalf("ErrSecretMissing = %+v", v)
	}
	if v := decideFailure(resolved, connection.ErrKeyStore); !v.isSkipped || v.skip.Reason != "key store failed" {
		t.Fatalf("ErrKeyStore = %+v", v)
	}
	if v := decideFailure(resolved, connection.ErrStaleRevision); !v.isSkipped || !v.isStale {
		t.Fatalf("ErrStaleRevision = %+v", v)
	}
	if v := decideFailure(resolved, &connection.StopError{Reason: connection.FailureReasonRejectedKey}); v.err == nil {
		t.Fatalf("StopError = %+v", v)
	}
	tryNextErr := &connection.TryNextError{Reason: connection.FailureReasonRateLimited, RetryAfter: 5 * time.Second}
	if v := decideFailure(resolved, tryNextErr); v.reason != connection.FailureReasonRateLimited || v.retryAfter != 5*time.Second {
		t.Fatalf("TryNextError = %+v", v)
	}
	if v := decideFailure(resolved, boom); v.reason != connection.FailureReasonUnavailable {
		t.Fatalf("unknown error = %+v", v)
	}

	// isRetried only retries FailureReasonUnavailable.
	if !isRetried(connection.FailureReasonUnavailable) || isRetried(connection.FailureReasonRateLimited) {
		t.Fatalf("isRetried mismatch")
	}

}
