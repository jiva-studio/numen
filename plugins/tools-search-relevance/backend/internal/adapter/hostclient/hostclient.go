// Package hostclient connects the search relevance plugin to the host clients named in the environment.
package hostclient

import (
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/changes"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/hostcall"
	"github.com/jiva-studio/numen/plugins/tools-search-relevance/backend/usecase/relevance"
)

// OpenFromEnv builds the host clients from the process environment. newRecords keeps the floor
// records in the store folder of a vault.
func OpenFromEnv(newRecords func(relevance.Folder) relevance.Records) (relevance.Hosts, error) {
	endpoint, err := hostcall.ReadEnv()
	if err != nil {
		return relevance.Hosts{}, err
	}
	client := host.NewHost(endpoint)
	search := host.NewSearchClient(endpoint)
	store := host.NewStoreClient(endpoint)
	notes := func(id domain.VaultID) host.NoteLookup { return client.Notes.With(id) }
	return relevance.Hosts{
		Floors: relevance.Host{
			OpenFeed: func(id domain.VaultID) changes.Source {
				return changes.Source{Feed: client.Files.With(id), Store: store.With(id), CursorFile: "calibration.cursor"}
			},
			Search: func(id domain.VaultID) relevance.Search {
				on := search.With(id)
				return relevance.Search{Index: on, Policy: on}
			},
			GetVault: notes,
			Store:    func(id domain.VaultID) relevance.Records { return newRecords(store.With(id)) },
		},
		Queue: host.NewQueueClient(endpoint),
	}, nil
}
