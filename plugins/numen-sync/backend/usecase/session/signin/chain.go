package signin

import (
	"bytes"
	"context"
	"errors"
	"time"

	identitylib "github.com/jiva-studio/numen/libs/shared/identity"
	domain "github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/ports"
)

const (
	// chainReadInterval and maxChainReads bound the wait for a restored identity to join the chain of its account. They
	// outlast one retry of the join, which Numen Account makes every fifteen seconds.
	chainReadInterval = 500 * time.Millisecond
	maxChainReads     = 40
)

var errSameChain = errors.New("the identity of this device did not join the chain of its account")

func readIdentity(ctx context.Context, identity Identity) (domain.Identity, error) {
	ctx, cancel := context.WithTimeout(ctx, hostCallTimeout)
	defer cancel()
	return identity.GetPublicIdentity(ctx)
}

// isJoinPending reports whether the join of a restored identity can still replace the presented chain by one the server takes:
// until the join, the chain of a restore shares no entry with the chain of its account.
func isJoinPending(presented, head []byte) bool {
	mine, err := identitylib.ParseChain(presented)
	if err != nil {
		return false
	}
	account, err := identitylib.ParseChain(head)
	return err == nil && !mine.HasSameGenesis(account)
}

func waitForOtherChain(ctx context.Context, identity Identity, clock ports.Clock, presented []byte) error {
	for range maxChainReads {
		public, err := readIdentity(ctx, identity)
		if err != nil {
			return err
		}
		if !bytes.Equal(public.Chain, presented) {
			return nil
		}
		if err := clock.Wait(ctx, chainReadInterval); err != nil {
			return err
		}
	}
	return errSameChain
}
