package ports

import (
	"context"

	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/trust"
)

// ReadAuthors returns the devices of the account: those of the chain of the server, checked against the chain of this device.
func ReadAuthors(ctx context.Context, device Identity, chain Chain) (trust.Authors, error) {
	// This read ends the session of an identity that was replaced, before the call to the server uses it.
	if _, err := device.GetPublicIdentity(ctx); err != nil {
		return trust.Authors{}, err
	}
	stored, err := chain.GetAccountChain(ctx)
	if err != nil {
		return trust.Authors{}, err
	}
	// The call can wait until a restored identity joins its account, which gives this device another chain.
	own, err := device.GetPublicIdentity(ctx)
	if err != nil {
		return trust.Authors{}, err
	}
	return trust.NewAuthors(own.Chain, stored)
}
