// Package service is the backend of Numen Compute: the composition root and the provider of its connection type.
package service

import (
	"net/http"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/account"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/connection"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/health"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/server"
	accountadapter "github.com/jiva-studio/numen/plugins/connections-compute/backend/internal/adapter/account"
	"github.com/jiva-studio/numen/plugins/connections-compute/backend/internal/adapter/clock"
	"github.com/jiva-studio/numen/plugins/connections-compute/backend/internal/adapter/compute"
	"github.com/jiva-studio/numen/plugins/connections-compute/backend/internal/adapter/stderr"
	"github.com/jiva-studio/numen/plugins/connections-compute/backend/internal/adapter/syncsignin"
	"github.com/jiva-studio/numen/plugins/connections-compute/backend/ports"
	"github.com/jiva-studio/numen/plugins/connections-compute/backend/usecase/chat"
	"github.com/jiva-studio/numen/plugins/connections-compute/backend/usecase/embed"
	"github.com/jiva-studio/numen/plugins/connections-compute/backend/usecase/hostsettings"
	"github.com/jiva-studio/numen/plugins/connections-compute/backend/usecase/limitnotice"
	"github.com/jiva-studio/numen/plugins/connections-compute/backend/usecase/signin"
)

// requestTimeout bounds one call of a server.
const requestTimeout = time.Minute

// Mount serves the provider of the connection type on s. The plugin signs in with the identity the host keeps, at
// the sign-in server of the settings, and calls the Compute server of the settings.
func Mount(s *server.Server) error {
	endpoint, err := s.GetHostEndpoint()
	if err != nil {
		return err
	}
	settings := &hostsettings.Store{}
	s.SetUpdateConfig(settings.Apply)
	built := build(machine{
		identity: accountadapter.New(account.NewClient(endpoint)),
		clock:    clock.System{},
		health:   health.NewClient(endpoint),
		report:   stderr.ReportError,
	}, settings, newHTTPClient(), newStreamHTTPClient())
	connection.Mount(s, built.roles())
	return nil
}

func newHTTPClient() *http.Client {
	return &http.Client{
		Timeout: requestTimeout,
		// A session sent to an https address never goes on to another address in clear text.
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}

func newStreamHTTPClient() *http.Client {
	// No timeout: a chat streams for as long as the model writes, and the chat bounds how long the server stays silent.
	return &http.Client{
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}

// machine is the adapters of the host and of this machine.
type machine struct {
	identity ports.Identity
	clock    ports.Clock
	health   ports.Health
	report   limitnotice.ReportFault
}

func build(machine machine, settings *hostsettings.Store, httpClient, streamClient *http.Client) *provider {
	sessions := signin.New(signin.Deps{
		Identity: machine.identity,
		Server:   syncsignin.New(settings.GetSignInServer, httpClient, machine.clock.Now),
		Clock:    machine.clock,
		Servers:  settings,
	})
	embeddings := embed.New(embed.Deps{Sessions: sessions, Server: compute.New(settings.GetServer, httpClient), Clock: machine.clock})
	chats := chat.New(chat.Deps{Sessions: sessions, Server: compute.New(settings.GetServer, streamClient)})
	return &provider{embed: embeddings, chat: chats, limits: limitnotice.New(machine.health, machine.report), server: settings.GetServer}
}
