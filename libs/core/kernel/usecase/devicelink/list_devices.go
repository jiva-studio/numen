package devicelink

import (
	"bytes"
	"context"
	"slices"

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

// Execute returns the active devices of the chain of this device in the order they were added, then the revoked ones in the order they
// were revoked, each with the device that removed it and when, and whether the recovery words added it. A device stays active until the server took its revoke: one whose revoke
// waits shows where the removal stands, and one whose revoke failed shows the reason. It returns ErrNoIdentity when this device holds
// none.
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
	return append(listed, listRemovedDevices(roster)...), nil
}

func listRemovedDevices(roster identitylib.Roster) []identitydomain.Device {
	names := map[string]string{}
	for _, device := range slices.Concat(roster.ListActive(), roster.ListRevoked()) {
		names[string(device.Public.Sign)] = device.Name
	}
	removed := make([]identitydomain.Device, 0, len(roster.ListRevoked()))
	for _, device := range roster.ListRevoked() {
		by, at, _ := roster.GetRemoval(device.Public.Sign)
		removed = append(removed, identitydomain.Device{
			Name:        device.Name,
			Fingerprint: device.Public.Fingerprint().String(),
			AddedAt:     device.AddedAt,
			IsRevoked:   true,
			RemovedBy:   names[string(by)],
			RemovedAt:   at,
		})
	}
	return removed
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
			IsThis:           bytes.Equal(device.Public.Sign, own),
			IsAddedWithWords: !byDevice[string(device.Public.Sign)],
		})
	}
	return listed
}
