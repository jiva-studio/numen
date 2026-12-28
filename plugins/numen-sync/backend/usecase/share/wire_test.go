package share

import (
	"context"

	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/internal/adapter/syncformat"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/ports"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/share/readshares"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/share/rewrap"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/share/sharelog"
)

// unitSources are the sources the unit tests wire the use cases over, as groups.Shares.NewShareDeps does; the tests of the
// package cannot import assembly, which imports the package.
type unitSources struct {
	Read           readshares.Deps
	ReaderChains   ports.ReaderChains
	Revisions      ports.RevisionHistory
	RevisionFormat note.RevisionFormat
	Chain          ports.Chain
	Health         ports.Health
	Clock          ports.Clock
	Locker         ports.VaultLocker
}

func (s unitSources) wire() Deps {
	return Deps{
		Reader: newReadShares(s), Writer: newWriter(s), Rotation: newRotation(s), Rewrap: newRewrap(s), Format: s.Read.ShareFormat, States: s.Read.States,
		Identity: s.Read.Identity, Locker: s.Locker, Random: s.Read.Random,
	}
}

func newReadShares(s unitSources) *readshares.ReadShares { return readshares.NewReadShares(s.Read) }

func newRotation(s unitSources) *sharelog.Rotation {
	return sharelog.NewRotation(s.Read.Random, syncformat.New(), s.ReaderChains, s.Health, describe)
}

const describedKey = "error.described"

func describe(context.Context, error) (detail string, params map[string]string) {
	return describedKey, nil
}

func newWriter(s unitSources) *sharelog.Writer {
	return sharelog.NewWriter(sharelog.Deps{
		Reader: newReadShares(s), Rotation: newRotation(s), Shares: s.Read.Shares, Format: s.Read.ShareFormat, Crypto: s.Read.Crypto,
		Identity: s.Read.Identity, Links: s.Read.Links, Entries: syncformat.New(), Clock: s.Clock, Random: s.Read.Random,
	})
}

func newRewrap(s unitSources) *rewrap.Rewrap {
	return rewrap.NewRewrap(rewrap.Deps{
		Links: s.Read.Links, Crypto: s.Read.Crypto, Identity: s.Read.Identity, Chain: s.Chain, Revisions: s.Revisions,
		RevisionFormat: s.RevisionFormat, Metas: syncformat.New(), Random: s.Read.Random,
	})
}
