// Package service is the backend of Numen Compute: the composition root and the search source.
package service

import (
	"net/http"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/account"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	hostdomain "github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/searchsource"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/server"
	accountadapter "github.com/jiva-studio/numen/plugins/connections-compute/backend/internal/adapter/account"
	"github.com/jiva-studio/numen/plugins/connections-compute/backend/internal/adapter/clock"
	"github.com/jiva-studio/numen/plugins/connections-compute/backend/internal/adapter/compute"
	"github.com/jiva-studio/numen/plugins/connections-compute/backend/internal/adapter/requestid"
	"github.com/jiva-studio/numen/plugins/connections-compute/backend/internal/adapter/syncsignin"
	"github.com/jiva-studio/numen/plugins/connections-compute/backend/ports"
	"github.com/jiva-studio/numen/plugins/connections-compute/backend/usecase/embed"
	"github.com/jiva-studio/numen/plugins/connections-compute/backend/usecase/hostsettings"
	"github.com/jiva-studio/numen/plugins/connections-compute/backend/usecase/search"
	"github.com/jiva-studio/numen/plugins/connections-compute/backend/usecase/signin"
)

// requestTimeout bounds one call of a server.
const requestTimeout = time.Minute

// Mount registers the search source on s. The plugin signs in with the identity the host keeps, at the sign-in
// server of the settings, and calls the Compute server of the settings.
func Mount(s *server.Server) error {
	endpoint, err := s.GetHostEndpoint()
	if err != nil {
		return err
	}
	settings := &hostsettings.Store{}
	s.SetUpdateConfig(settings.Apply)
	source := build(machine{
		identity: accountadapter.New(account.NewClient(endpoint)),
		clock:    clock.System{},
		ids:      requestid.Random{},
		places:   openPlaces(host.NewSearchClient(endpoint)),
	}, settings, &http.Client{Timeout: requestTimeout})
	searchsource.Mount(s, source)
	return nil
}

// machine is the adapters of the host and of this machine.
type machine struct {
	identity ports.Identity
	clock    ports.Clock
	ids      ports.RequestIDs
	places   ports.OpenPlace
}

func build(machine machine, settings *hostsettings.Store, httpClient *http.Client) sourceHandler {
	sessions := signin.New(signin.Deps{
		Identity: machine.identity,
		Server:   syncsignin.New(settings.GetSignInServer, httpClient, machine.clock.Now),
		Clock:    machine.clock,
	})
	server := compute.New(settings.GetServer, httpClient)
	embeddings := embed.New(embed.Deps{Sessions: sessions, Server: server, IDs: machine.ids})
	return sourceHandler{embed: embeddings, search: search.New(embeddings, machine.places)}
}

func openPlaces(client *host.SearchClient) ports.OpenPlace {
	return func(vaultID string) (host.PlaceSearch, error) {
		return client.With(hostdomain.VaultID(vaultID)), nil
	}
}
