// Package service is the backend of Numen Compute: the composition root, the search source and the provider of
// speech.transcribe.
package service

import (
	"net/http"
	"sync"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/account"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/connection"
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
	"github.com/jiva-studio/numen/plugins/connections-compute/backend/usecase/search"
	"github.com/jiva-studio/numen/plugins/connections-compute/backend/usecase/signin"
	"github.com/jiva-studio/numen/plugins/connections-compute/backend/usecase/transcribe"
)

const (
	// settingServer is the setting of the address of the Compute server.
	settingServer = "server"
	// settingSignInServer is the setting of the address of the server this device signs in to.
	settingSignInServer = "signInServer"
	// requestTimeout bounds one call of a server; a recording of several minutes uploads within it.
	requestTimeout = 2 * time.Minute
)

// Mount registers the search source and the provider of speech.transcribe on s. The plugin signs in with the
// identity the host keeps, at the sign-in server of the settings, and calls the Compute server of the settings.
func Mount(s *server.Server) error {
	endpoint, err := s.GetHostEndpoint()
	if err != nil {
		return err
	}
	settings := &addresses{}
	s.SetUpdateConfig(settings.update)
	source, provider := build(machine{
		identity: accountadapter.New(account.NewClient(endpoint)),
		clock:    clock.System{},
		ids:      requestid.Random{},
		places:   openPlaces(host.NewSearchClient(endpoint)),
	}, settings, &http.Client{Timeout: requestTimeout})
	searchsource.Mount(s, source)
	connection.Mount(s, provider)
	return nil
}

// machine is the adapters of the host and of this machine.
type machine struct {
	identity ports.Identity
	clock    ports.Clock
	ids      ports.RequestIDs
	places   ports.OpenPlace
}

// build returns the search source and the provider over the adapters, the servers of the settings and the HTTP
// client that reaches them.
func build(machine machine, settings *addresses, httpClient *http.Client) (sourceHandler, connection.Provider) {
	sessions := signin.New(signin.Deps{
		Identity: machine.identity,
		Server:   syncsignin.New(settings.getSignInServer, httpClient, machine.clock.Now),
		Clock:    machine.clock,
	})
	server := compute.New(settings.getServer, httpClient)
	embeddings := embed.New(embed.Deps{Sessions: sessions, Server: server, IDs: machine.ids})
	source := sourceHandler{embed: embeddings, search: search.New(embeddings, machine.places)}
	return source, newProvider(transcribe.New(transcribe.Deps{Sessions: sessions, Server: server, IDs: machine.ids}), machine.clock)
}

func openPlaces(client *host.SearchClient) ports.OpenPlace {
	return func(vaultID string) (host.PlaceSearch, error) {
		return client.With(hostdomain.VaultID(vaultID)), nil
	}
}

// addresses are the server addresses of the settings, which the host may change at any time.
type addresses struct {
	mu       sync.Mutex
	server   string
	signInAt string
}

func (a *addresses) update(values map[string]string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.server, a.signInAt = values[settingServer], values[settingSignInServer]
}

func (a *addresses) getServer() string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.server
}

func (a *addresses) getSignInServer() string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.signInAt
}
