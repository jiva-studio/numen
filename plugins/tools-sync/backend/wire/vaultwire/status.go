package vaultwire

import (
	"context"
	"reflect"
	"time"

	"github.com/jiva-studio/numen/plugins/tools-sync/backend/api"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
)

const (
	statusReadInterval = time.Second
	statusResendAfter  = 30 * time.Second
)

// ReadStatusChange returns the status of this device and its vaults, as GetStatus and ListVaults answer them. Neither
// calls the sync server.
func (v *VaultList) ReadStatusChange(ctx context.Context) (api.StatusChange, error) {
	status, err := v.GetStatus(ctx, api.GetStatusRequest{})
	if err != nil {
		return api.StatusChange{Status: status, Vaults: nil}, err
	}
	listed, err := v.ListVaults(ctx, api.ListVaultsRequest{})
	return api.StatusChange{Status: status, Vaults: listed.Vaults}, err
}

// WatchStatus sends what read returns when the stream starts, then each time it changes, reading it every second, and
// again after 30 s without a change, so a stream whose window closed ends at that send. It ends with the first failed
// wait, read or send.
func WatchStatus(ctx context.Context, clock ports.Clock, read func(context.Context) (api.StatusChange, error), send func(api.StatusChange) error) error {
	var last api.StatusChange
	var sentAt time.Time
	isSent := false
	for {
		change, err := read(ctx)
		if err != nil {
			return err
		}
		if !isSent || !reflect.DeepEqual(change, last) || clock.Now().Sub(sentAt) >= statusResendAfter {
			if err := send(change); err != nil {
				return err
			}
			last, sentAt, isSent = change, clock.Now(), true
		}
		if err := clock.Wait(ctx, statusReadInterval); err != nil {
			return err
		}
	}
}
