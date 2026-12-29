package signin

import (
	"bytes"
	"context"
	"errors"
	"time"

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
