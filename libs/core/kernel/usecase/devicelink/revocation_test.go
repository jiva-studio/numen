package devicelink

import (
	"crypto/rand"
	"errors"
	"testing"
	"time"

	identitydomain "github.com/jiva-studio/numen/libs/core/kernel/domain/identity"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
)

func TestRevocation_AnswerOfTheServerEndsTheRevoke(t *testing.T) {
	now := time.Date(2026, time.November, 22, 12, 0, 0, 0, time.UTC)
	record, state := createIdentity(t, now)
	rev := revocation{record: record, clock: testsupport.NewClockAt(now), random: rand.Reader}

	t.Run("a chain that cannot be read", func(t *testing.T) {
		store := newRevokeStore(&changeSignal{})
		store.revoke = &pendingRevoke{chain: state.Chain, attempts: maxRevokeAttempts}
		if err := rev.answerLocked(t.Context(), store, false, []byte("invalid-chain")); err == nil {
			t.Error("answerLocked accepted the chain")
		}
		if store.revoke == nil {
			t.Error("the revoke is no longer pending")
		}
	})
	t.Run("the last attempt", func(t *testing.T) {
		store := newRevokeStore(&changeSignal{})
		store.revoke = &pendingRevoke{chain: state.Chain, attempts: maxRevokeAttempts}
		if err := rev.answerLocked(t.Context(), store, false, state.Chain.Bytes()); !errors.Is(err, identitydomain.ErrRevokeRaced) {
			t.Errorf("answerLocked = %v, want ErrRevokeRaced", err)
		}
		if store.revoke != nil {
			t.Error("the revoke is still pending")
		}
	})
	t.Run("an accepted chain", func(t *testing.T) {
		store := newRevokeStore(&changeSignal{})
		store.revoke = &pendingRevoke{chain: state.Chain}
		if err := rev.answerLocked(t.Context(), store, true, nil); err != nil || store.revoke != nil {
			t.Errorf("answerLocked = %v with the pending revoke %v", err, store.revoke)
		}
	})
}
