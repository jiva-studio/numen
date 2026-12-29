package devicelink

import (
	"errors"
	"testing"

	identitydomain "github.com/jiva-studio/numen/libs/core/kernel/domain/identity"
)

func TestRevocation_AnswerOfTheServerEndsTheRevoke(t *testing.T) {
	cases := map[string]struct {
		attempts  int
		accepted  bool
		getLatest func(a *account) []byte
		want      error
		isPending bool
	}{
		"a chain that cannot be read": {
			attempts: maxRevokeAttempts, getLatest: func(*account) []byte { return []byte("invalid-chain") }, isPending: true,
		},
		"the last attempt": {
			attempts: maxRevokeAttempts, getLatest: func(a *account) []byte { return a.joined.Bytes() }, want: identitydomain.ErrRevokeRaced,
		},
		"an accepted chain": {accepted: true, getLatest: func(*account) []byte { return nil }},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			a, _ := newTwoDevices(t)
			if err := NewRevokeDevice(a.deps).Execute(t.Context(), a.joiner.Public().Fingerprint().String()); err != nil {
				t.Fatal(err)
			}
			pending := a.revokes.removals.pending[0]
			pending.attempts = c.attempts
			offer := revokeOffer{device: pending.device, chain: pending.chain}

			err := a.deps.getRevocation().answerLocked(t.Context(), a.revokes, offer, c.accepted, c.getLatest(a))

			if (err != nil) == c.accepted || (c.want != nil && !errors.Is(err, c.want)) {
				t.Errorf("answerLocked = %v, want %v", err, c.want)
			}
			if isPending := len(a.revokes.removals.pending) == 1; isPending != c.isPending {
				t.Errorf("the revoke is pending = %v, want %v", isPending, c.isPending)
			}
		})
	}
}
