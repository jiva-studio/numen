package identity

import (
	"context"
	"io"

	identitydomain "github.com/jiva-studio/numen/libs/core/kernel/domain/identity"
	identitylib "github.com/jiva-studio/numen/libs/shared/identity"
)

// SealData encrypts data of a plugin with the account keys of this device.
type SealData struct {
	records records
	pending restoreReader
	random  io.Reader
}

// NewSealData returns the use case that seals data for a plugin.
func NewSealData(d Deps) *SealData {
	return &SealData{records: d.records, pending: d.progress.pending, random: d.random}
}

// Execute seals plain for the plugin and the context with the keys of the record, which it unwraps for the
// call only. It returns identity.ErrNoIdentity when the key store holds no record, and identity.ErrRestorePending while the join
// of a restored identity is pending, since the join replaces the account keys.
func (u *SealData) Execute(ctx context.Context, pluginID string, dataContext, plain []byte) ([]byte, error) {
	keys, err := readAccountKeys(ctx, u.records, u.pending, pluginID)
	if err != nil {
		return nil, err
	}
	return keys.SealForPlugin(u.random, pluginID, dataContext, plain)
}

func readAccountKeys(ctx context.Context, records records, pending restoreReader, pluginID string) (identitylib.AccountKeys, error) {
	if pluginID == "" {
		return identitylib.AccountKeys{}, errNoPluginID
	}
	if err := refuseBeforeJoin(ctx, pending); err != nil {
		return identitylib.AccountKeys{}, err
	}
	state, err := records.readState(ctx)
	if err != nil {
		return identitylib.AccountKeys{}, err
	}
	return state.OpenAccountKeys()
}

// refuseBeforeJoin refuses what a plugin would sign or seal with an identity whose keys and chain the pending join of a restore replaces.
func refuseBeforeJoin(ctx context.Context, pending restoreReader) error {
	if pending.read(ctx) != nil {
		return identitydomain.ErrRestorePending
	}
	return nil
}
