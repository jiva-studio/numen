package transfer_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/transfer"
)

func TestVault_GetNewestAndGetKey(t *testing.T) {
	k0 := [32]byte{1}
	k1 := [32]byte{2}
	k2 := [32]byte{3}

	baseOnly := transfer.Vault{Key: k0}
	if got := baseOnly.GetNewest(); got.Epoch != 0 || got.Key != k0 {
		t.Fatalf("baseOnly.GetNewest() = %+v, want epoch 0", got)
	}
	if got, ok := baseOnly.GetKey(0); !ok || got != k0 {
		t.Fatalf("GetKey(0) = (%v, %v), want k0", got, ok)
	}
	if got, ok := baseOnly.GetKey(1); ok || got != ([32]byte{}) {
		t.Fatalf("GetKey(1) = (%v, %v), want missing", got, ok)
	}

	multi := transfer.Vault{
		Key: k0,
		Later: []transfer.EpochKey{
			{Epoch: 1, Key: k1},
			{Epoch: 2, Key: k2},
		},
	}
	if got := multi.GetNewest(); got.Epoch != 2 || got.Key != k2 {
		t.Fatalf("multi.GetNewest() = %+v, want epoch 2", got)
	}
	if got, ok := multi.GetKey(1); !ok || got != k1 {
		t.Fatalf("GetKey(1) = (%v, %v), want k1", got, ok)
	}
	if got, ok := multi.GetKey(2); !ok || got != k2 {
		t.Fatalf("GetKey(2) = (%v, %v), want k2", got, ok)
	}
	if _, ok := multi.GetKey(3); ok {
		t.Fatal("GetKey(3) = true, want false")
	}
}

func TestIsURLUsableAndReservationUsableAt(t *testing.T) {
	now := time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC)

	if !transfer.IsURLUsable(time.Time{}, now) {
		t.Error("zero expiry should be usable")
	}
	if !transfer.IsURLUsable(now.Add(transfer.URLMargin+time.Second), now) {
		t.Error("expiry beyond margin should be usable")
	}
	if transfer.IsURLUsable(now.Add(transfer.URLMargin), now) {
		t.Error("expiry equal to margin should not be usable")
	}
	if transfer.IsURLUsable(now.Add(transfer.URLMargin-time.Second), now) {
		t.Error("expiry within margin should not be usable")
	}

	res := transfer.BlobReservation{ExpiresAt: now.Add(transfer.URLMargin + time.Second)}
	if !res.IsUsableAt(now) {
		t.Error("BlobReservation.IsUsableAt should be true")
	}
	expired := transfer.BlobReservation{ExpiresAt: now.Add(transfer.URLMargin)}
	if expired.IsUsableAt(now) {
		t.Error("BlobReservation.IsUsableAt should be false at margin")
	}
}

func TestErrors_FormatAndUnwrap(t *testing.T) {
	cause := errors.New("root cause")

	t.Run("LostBlobsError", func(t *testing.T) {
		noCause := transfer.LostBlobsError{}
		if noCause.Error() == "" || noCause.Unwrap() != nil {
			t.Fatalf("noCause = (%q, %v)", noCause.Error(), noCause.Unwrap())
		}
		withCause := transfer.LostBlobsError{Cause: cause}
		if withCause.Error() != "root cause" || !errors.Is(withCause, cause) {
			t.Fatalf("withCause = (%q, %v)", withCause.Error(), withCause.Unwrap())
		}
	})

	t.Run("QuotaExceededError", func(t *testing.T) {
		noCause := transfer.QuotaExceededError{Used: 100, Limit: 50}
		if !strings.Contains(noCause.Error(), "100") || !strings.Contains(noCause.Error(), "50") || noCause.Unwrap() != nil {
			t.Fatalf("noCause = (%q, %v)", noCause.Error(), noCause.Unwrap())
		}
		withCause := transfer.QuotaExceededError{Cause: cause}
		if withCause.Error() != "root cause" || !errors.Is(withCause, cause) {
			t.Fatalf("withCause = (%q, %v)", withCause.Error(), withCause.Unwrap())
		}
	})

	t.Run("AccountRestrictedError", func(t *testing.T) {
		noCause := transfer.AccountRestrictedError{ReasonCode: "abuse"}
		if !strings.Contains(noCause.Error(), "abuse") || noCause.Unwrap() != nil {
			t.Fatalf("noCause = (%q, %v)", noCause.Error(), noCause.Unwrap())
		}
		withCause := transfer.AccountRestrictedError{Cause: cause}
		if withCause.Error() != "root cause" || !errors.Is(withCause, cause) {
			t.Fatalf("withCause = (%q, %v)", withCause.Error(), withCause.Unwrap())
		}
	})

	t.Run("BlobNotReadyError", func(t *testing.T) {
		noCause := transfer.BlobNotReadyError{Index: 7}
		if !strings.Contains(noCause.Error(), "7") || noCause.Unwrap() != nil {
			t.Fatalf("noCause = (%q, %v)", noCause.Error(), noCause.Unwrap())
		}
		withCause := transfer.BlobNotReadyError{Cause: cause}
		if withCause.Error() != "root cause" || !errors.Is(withCause, cause) {
			t.Fatalf("withCause = (%q, %v)", withCause.Error(), withCause.Unwrap())
		}
	})

	t.Run("StorageError", func(t *testing.T) {
		noCause := transfer.StorageError{Status: 403, Code: "AccessDenied"}
		if !strings.Contains(noCause.Error(), "403") || !strings.Contains(noCause.Error(), "AccessDenied") || noCause.Unwrap() != nil {
			t.Fatalf("noCause = (%q, %v)", noCause.Error(), noCause.Unwrap())
		}
		withCause := transfer.StorageError{Status: 500, Cause: cause}
		if withCause.Error() != "root cause" || !errors.Is(withCause, cause) {
			t.Fatalf("withCause = (%q, %v)", withCause.Error(), withCause.Unwrap())
		}

		for _, tc := range []struct {
			status    int
			transient bool
			denied    bool
			rejected  bool
		}{
			{status: 403, transient: false, denied: true, rejected: true},
			{status: 400, transient: false, denied: false, rejected: true},
			{status: 408, transient: true, denied: false, rejected: false},
			{status: 429, transient: true, denied: false, rejected: false},
			{status: 499, transient: false, denied: false, rejected: true},
			{status: 500, transient: true, denied: false, rejected: false},
			{status: 503, transient: true, denied: false, rejected: false},
		} {
			err := transfer.StorageError{Status: tc.status}
			if err.IsTransient() != tc.transient {
				t.Errorf("status %d: IsTransient = %v, want %v", tc.status, err.IsTransient(), tc.transient)
			}
			if err.IsAccessDenied() != tc.denied {
				t.Errorf("status %d: IsAccessDenied = %v, want %v", tc.status, err.IsAccessDenied(), tc.denied)
			}
			if transfer.IsRejectedByStorage(err) != tc.rejected {
				t.Errorf("status %d: IsRejectedByStorage = %v, want %v", tc.status, transfer.IsRejectedByStorage(err), tc.rejected)
			}
		}
		if transfer.IsRejectedByStorage(cause) {
			t.Error("non-StorageError should not be rejected by storage")
		}
	})
}
