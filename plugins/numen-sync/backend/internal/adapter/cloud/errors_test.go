package cloud

import (
	"bytes"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/shared/accountprotocol"
	"github.com/jiva-studio/numen/libs/shared/syncprotocol"
	syncclient "github.com/jiva-studio/numen/libs/shared/syncprotocol/client"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/subscription"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/vaultlink"
)

func TestClassifyError_MapsWireSentinelsDetailsAndPassthrough(t *testing.T) {
	t.Parallel()
	if got := classifyError(nil); got != nil {
		t.Fatalf("classifyError(nil) = %v, want nil", got)
	}

	unrelated := errors.New("unrelated")
	sentinelCases := []struct {
		wire   error
		domain error
	}{
		{accountprotocol.ErrUnreachable, session.ErrUnreachable},
		{accountprotocol.ErrUnauthenticated, session.ErrUnauthenticated},
		{accountprotocol.ErrUpdateRequired, session.ErrUpdateRequired},
		{accountprotocol.ErrInsecureAddress, session.ErrInsecureAddress},
		{accountprotocol.ErrRateLimited, session.ErrRateLimited},
		{accountprotocol.ErrRevokeBoundaryStale, session.ErrRevokeBoundaryStale},
		{syncprotocol.ErrNoVault, vaultlink.ErrNoVault},
		{accountprotocol.ErrWriteNotAllowed, transfer.ErrWriteNotAllowed},
		{syncprotocol.ErrInvalidRevision, transfer.ErrInvalidRevision},
		{syncclient.ErrTransferStalled, transfer.ErrTransferStalled},
		{accountprotocol.ErrAlreadySubscribed, subscription.ErrAlreadySubscribed},
		{accountprotocol.ErrKeyNotFound, subscription.ErrNoSuchKey},
		{accountprotocol.ErrKeyUsed, subscription.ErrKeyUsed},
		{accountprotocol.ErrPaymentReversed, subscription.ErrPaymentReversed},
		{accountprotocol.ErrBillingUnavailable, subscription.ErrBillingUnavailable},
		{accountprotocol.ErrNoActiveSubscription, subscription.ErrNoActiveSubscription},
		{accountprotocol.ErrSamePlan, subscription.ErrSamePlan},
		{accountprotocol.ErrUnknownPlan, subscription.ErrUnknownPlan},
	}
	for _, tc := range sentinelCases {
		wrapped := fmt.Errorf("rpc: %w", tc.wire)
		got := classifyError(wrapped)
		if !errors.Is(got, tc.domain) {
			t.Errorf("classifyError(%v): errors.Is(%v) = false, want true", tc.wire, tc.domain)
		}
		if !errors.Is(got, tc.wire) {
			t.Errorf("classifyError(%v): Unwrap lost original error", tc.wire)
		}
		if errors.Is(got, unrelated) {
			t.Errorf("classifyError(%v): errors.Is(unrelated) = true, want false", tc.wire)
		}
	}

	quotaWire := syncprotocol.QuotaExceededError{Used: 100, Limit: 200}
	if q, ok := errors.AsType[transfer.QuotaExceededError](classifyError(quotaWire)); !ok || q.Used != 100 || q.Limit != 200 || !errors.Is(q.Cause, quotaWire) {
		t.Errorf("classifyError(QuotaExceeded) = (%+v, %v), want Used=100 Limit=200", q, ok)
	}

	restrictedWire := accountprotocol.AccountRestrictedError{ReasonCode: "abuse_review"}
	if r, ok := errors.AsType[transfer.AccountRestrictedError](classifyError(restrictedWire)); !ok || r.ReasonCode != "abuse_review" {
		t.Errorf("classifyError(AccountRestricted) = (%+v, %v), want ReasonCode=abuse_review", r, ok)
	}
	if errors.Is(classifyError(restrictedWire), transfer.ErrWriteNotAllowed) {
		t.Error("classifyError(AccountRestricted) reads as ErrWriteNotAllowed, want a restricted account")
	}

	blobWire := syncprotocol.BlobNotReadyError{Index: 3}
	if b, ok := errors.AsType[transfer.BlobNotReadyError](classifyError(blobWire)); !ok || b.Index != 3 || !errors.Is(b.Cause, blobWire) {
		t.Errorf("classifyError(BlobNotReady) = (%+v, %v), want Index=3", b, ok)
	}

	limitedWire := fmt.Errorf("rpc: %w", accountprotocol.RateLimitedError{RetryAfter: 30 * time.Second})
	if l, ok := errors.AsType[session.RateLimitedError](classifyError(limitedWire)); !ok || l.RetryAfter != 30*time.Second || !errors.Is(l, session.ErrRateLimited) || !errors.Is(l, limitedWire) {
		t.Errorf("classifyError(RateLimited) = (%+v, %v), want RetryAfter=30s that reads as ErrRateLimited", l, ok)
	}

	staleWire := accountprotocol.ChainStaleError{Head: []byte{1, 2, 3}}
	if s, ok := errors.AsType[session.ChainStaleError](classifyError(staleWire)); !ok || !bytes.Equal(s.Head, []byte{1, 2, 3}) {
		t.Errorf("classifyError(ChainStale) = (%+v, %v), want Head=010203", s, ok)
	} else if cause, ok := errors.AsType[accountprotocol.ChainStaleError](s.Cause); !ok || !bytes.Equal(cause.Head, staleWire.Head) {
		t.Errorf("ChainStaleError.Cause = %v, want ChainStaleError with Head=010203", s.Cause)
	}

	plain := errors.New("plain error")
	if got := classifyError(plain); !errors.Is(got, plain) {
		t.Errorf("classifyError(plain) = %v, want %v", got, plain)
	}
}

func TestCheckAddress_ClassifiesAddressErrors(t *testing.T) {
	t.Parallel()
	if err := CheckAddress("https://sync.example.com"); err != nil {
		t.Errorf("CheckAddress(https) = %v, want nil", err)
	}
	if err := CheckAddress("http://sync.example.com"); !errors.Is(err, session.ErrInsecureAddress) {
		t.Errorf("CheckAddress(http) = %v, want ErrInsecureAddress", err)
	}
}
