// Package datawire answers the methods of the settings view about what syncs beside the notes.
package datawire

import (
	"context"

	"github.com/jiva-studio/numen/plugins/numen-sync/backend/api"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/syncdata"
)

// Data answers the methods about the declared data.
type Data struct {
	list *syncdata.ListEntries
	set  *syncdata.SetEntry
}

// New returns the methods over the use cases they run.
func New(list *syncdata.ListEntries, set *syncdata.SetEntry) *Data {
	return &Data{list: list, set: set}
}

// ListSyncedData lists the declared data with its switches.
func (d *Data) ListSyncedData(ctx context.Context, _ api.ListSyncedDataRequest) (api.ListSyncedDataResponse, error) {
	listed, err := d.list.Execute(ctx)
	if err != nil {
		return api.ListSyncedDataResponse{}, err
	}
	entries := make([]api.SyncedData, len(listed))
	for i, one := range listed {
		entries[i] = api.SyncedData{Owner: one.Key.Owner, ID: one.Key.ID, Titles: one.Titles, Descriptions: one.Descriptions, IsOn: one.IsOn}
	}
	return api.ListSyncedDataResponse{Entries: entries}, nil
}

// SetSyncedData turns a declared entry on or off on this device.
func (d *Data) SetSyncedData(ctx context.Context, request api.SetSyncedDataRequest) (api.SetSyncedDataResponse, error) {
	return api.SetSyncedDataResponse{}, d.set.Execute(ctx, vaultlink.DataKey{Owner: request.Owner, ID: request.ID}, request.IsOn)
}
