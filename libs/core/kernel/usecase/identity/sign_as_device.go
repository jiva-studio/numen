package identity

import (
	"context"
	"errors"

	identitydomain "github.com/jiva-studio/numen/libs/core/kernel/domain/identity"
)

var errNoPluginID = errors.New("a signature needs the id of the plugin")

type SignAsDevice struct {
	records records
	pending restoreReader
}

// NewSignAsDevice returns the use case that signs a message of a plugin with the device key.
func NewSignAsDevice(d Deps) *SignAsDevice {
	return &SignAsDevice{records: d.records, pending: d.progress.pending}
}

// Execute signs message under the plugin id, so a signature made for one plugin never verifies for
// another. It returns identity.ErrNoIdentity when the key store holds no record, and identity.ErrRestorePending while the join of
// a restored identity is pending: the device is in no chain another device or a server holds yet.
func (u *SignAsDevice) Execute(ctx context.Context, pluginID string, message []byte) ([]byte, error) {
	if pluginID == "" {
		return nil, errNoPluginID
	}
	if err := refuseBeforeJoin(ctx, u.pending); err != nil {
		return nil, err
	}
	record, err := u.records.readRecord(ctx)
	if isNoKey(err) {
		return nil, identitydomain.ErrNoIdentity
	}
	if err != nil {
		return nil, err
	}
	signature := record.Device.SignForPlugin(pluginID, message)
	return signature[:], nil
}
