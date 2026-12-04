// Package sharelog follows the share log a server serves to a reader: it refuses an owner chain shorter than the
// one the reader holds and verifies the entries against the chains of the owner.
package sharelog

import (
	"context"
	"errors"

	"github.com/jiva-studio/numen/libs/shared/identity"
	domainshare "github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/share"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/trust"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
)

// ErrChainRolledBack means the server serves an owner chain that the chain the reader holds extends.
var ErrChainRolledBack = errors.New("the server serves an owner chain shorter than the one stored")

// Request is a page of the share log to follow: the share, the signing key of the reader, the owner chain the
// reader holds and the one the server serves, the entries and the seal of the page, and the position they continue.
type Request struct {
	ShareRootID []byte
	Reader      []byte
	StoredChain []byte
	ServedChain []byte
	Entries     []*domainshare.LogEntry
	Seal        *domainshare.ReaderSeal
	From        domainshare.Position
}

// Follower follows the share logs of received shares.
type Follower struct {
	box    ports.Box
	format domainshare.LogFormat
}

// NewFollower returns the follower over the box of this account and the format of the log.
func NewFollower(box ports.Box, format domainshare.LogFormat) Follower {
	return Follower{box: box, format: format}
}

// Follow verifies the entries from the position of the request and returns the position they lead to and the
// authors the chains of the owner trust.
func (f Follower) Follow(ctx context.Context, in Request) (domainshare.Position, trust.Authors, error) {
	if err := refuseShorterChain(in.StoredChain, in.ServedChain); err != nil {
		return domainshare.Position{}, trust.Authors{}, err
	}
	authors, err := trust.NewAuthors(in.StoredChain, in.ServedChain)
	if err != nil {
		return domainshare.Position{}, trust.Authors{}, err
	}
	rules := domainshare.Rules{
		ShareRootID: in.ShareRootID, Reader: in.Reader, Authors: authors, Open: f.box.OpenBox, Format: f.format,
		LogID: trust.GetShareLogID(in.ShareRootID),
	}
	follower := domainshare.NewFollower(rules, in.From)
	if err := follower.Follow(ctx, in.Entries, in.Seal); err != nil {
		return domainshare.Position{}, trust.Authors{}, err
	}
	return follower.GetPosition(), authors, nil
}

func refuseShorterChain(stored, served []byte) error {
	if len(stored) == 0 {
		return nil
	}
	storedChain, err := identity.ParseChain(stored)
	if err != nil {
		return err
	}
	servedChain, err := identity.ParseChain(served)
	if err != nil {
		return err
	}
	if servedChain.Len() < storedChain.Len() && storedChain.IsExtensionOf(servedChain) {
		return ErrChainRolledBack
	}
	return nil
}
