package devicelink

import (
	"bytes"
	"context"

	identitydomain "github.com/jiva-studio/numen/libs/core/kernel/domain/identity"
	identitylib "github.com/jiva-studio/numen/libs/shared/identity"
)

type ListDevices struct {
	record  IdentityRecord
	revokes revokeHold
}

// NewListDevices returns the use case that lists the devices of the account.
func NewListDevices(d Deps) *ListDevices {
	return &ListDevices{record: d.record, revokes: d.revokes}
}

// Execute returns the active devices of the chain of this device in the order they were added; the revoked ones are left out. A device
// stays until the server took its revoke: one whose revoke waits shows where the removal stands, and one whose revoke failed shows the
// reason. A device the recovery words added is marked so. It returns ErrNoIdentity when this device holds none.
func (u *ListDevices) Execute(ctx context.Context) ([]identitydomain.Device, error) {
	state, err := u.record.ReadState(ctx)
	if err != nil {
		return nil, err
	}
	roster := state.Chain.GetRoster()
	active := roster.ListActive()
	listed := listDevices(roster, state.Record.Device.SignerKey())
	store, release := u.revokes.hold()
	defer release()
	for at, device := range active {
		if pending := store.revoke; pending != nil && bytes.Equal(device.Public.Sign, pending.device) {
			listed[at].Removal = pending.getRemoval()
			continue
		}
		if reason, isFailed := store.failures[string(device.Public.Sign)]; isFailed {
			listed[at].Removal, listed[at].RemovalDetail = identitydomain.RemovalFailed, reason
		}
	}
	return listed, nil
}

func listDevices(roster identitylib.Roster, own []byte) []identitydomain.Device {
	byDevice := map[string]bool{}
	for _, addition := range roster.ListDeviceAdditions() {
		byDevice[string(addition.Device)] = true
	}
	listed := make([]identitydomain.Device, 0, len(roster.ListActive()))
	for _, device := range roster.ListActive() {
		listed = append(listed, identitydomain.Device{
			Name:             device.Name,
			Fingerprint:      device.Public.Fingerprint().String(),
			AddedAt:          device.AddedAt,
			IsThis:           !bytes.Equal(device.Public.Sign, own),
			IsAddedWithWords: !byDevice[string(device.Public.Sign)],
		})
	}
	return listed
}
