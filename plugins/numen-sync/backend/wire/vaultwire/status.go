package vaultwire

import (
	"context"
	"reflect"
	"time"

	"github.com/jiva-studio/numen/plugins/numen-sync/backend/api"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/ports"
)

const (
	statusReadInterval = time.Second
	statusResendReads  = 30
)

// ReadStatusChange returns the status of this device and its vaults, as GetStatus and ListVaults answer them; a device
// without identity lists no vaults. Only the list calls the sync server, for its usage while a vault syncs, at most
// every ten seconds.
func (v *VaultList) ReadStatusChange(ctx context.Context) (api.StatusChange, error) {
	status, err := v.status.Execute(ctx)
	if err != nil || !status.HasIdentity {
		return api.StatusChange{Status: getAPIStatus(status), Phase: api.SyncPhaseNone, Vaults: nil}, err
	}
	listed, err := v.list.Execute(ctx, status.GetDevice())
	return api.StatusChange{Status: getAPIStatus(status), Phase: api.SyncPhase(listed.Phase), Vaults: getAPIVaults(listed.Vaults)}, err
}

// WatchStatus sends what read returns when the stream starts, then each time it changes, reading it every second, and
// again after 30 reads without a change, so a stream whose window closed ends at that send. It ends with the first failed
// wait, read or send.
func WatchStatus(ctx context.Context, clock ports.Clock, read func() (api.StatusChange, error), send func(api.StatusChange) error) error {
	var last api.StatusChange
	unchanged := 0
	isSent := false
	for {
		change, err := read()
		if err != nil {
			return err
		}
		if !isSent || !reflect.DeepEqual(change, last) || unchanged >= statusResendReads {
			if err := send(change); err != nil {
				return err
			}
			last, unchanged, isSent = change, 0, true
		}
		unchanged++
		if err := clock.Wait(ctx, statusReadInterval); err != nil {
			return err
		}
	}
}
