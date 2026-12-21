// Package service is the backend of the embeddings plugin.
package service

import (
	modelprocess "github.com/jiva-studio/numen/libs/plugin/sdk-go/process"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/clock"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/health"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	hostdomain "github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/hostcall"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/searchsource"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/server"
	"github.com/jiva-studio/numen/plugins/engines-embeddings/backend/internal/adapter/console"
	"github.com/jiva-studio/numen/plugins/engines-embeddings/backend/internal/adapter/environment"
	"github.com/jiva-studio/numen/plugins/engines-embeddings/backend/internal/adapter/hostmodel"
	"github.com/jiva-studio/numen/plugins/engines-embeddings/backend/internal/adapter/process"
	"github.com/jiva-studio/numen/plugins/engines-embeddings/backend/internal/adapter/profilefiles"
	"github.com/jiva-studio/numen/plugins/engines-embeddings/backend/internal/adapter/sourcehealth"
	"github.com/jiva-studio/numen/plugins/engines-embeddings/backend/ports"
	"github.com/jiva-studio/numen/plugins/engines-embeddings/backend/usecase/serving"
)

// localModel is how the server finds and opens the model of this machine.
type localModel struct {
	catalog ports.ModelCatalog
	open    ports.OpenEmbedder
}

func newServer(profiles profilefiles.Directory, open ports.OpenModels, openLocal ports.OpenEmbedder, queue host.InferenceQueue) *serving.Server {
	local := chooseLocalModel(localModel{
		catalog: serving.NewCatalog(profiles, environment.Variables{}, console.Report),
		open:    openLocal,
	})
	return serving.New(serving.Ports{
		Queue: queue, Machine: process.Process{},
		Catalog:    local.catalog,
		OpenLocal:  local.open,
		OpenModels: open,
		Report:     console.Report,
	})
}

// Mount registers the search source service on s, with the model the environment configures. The
// model closes with s. The model API, the index and the list of health items are those of the host the
// core gave s.
func Mount(s *server.Server) error {
	return mount(s, host.NewInferenceQueue(s.GetHostEndpoint), hostmodel.OpenFromHost(s.GetHostEndpoint, clock.System{}), getPlaces(s.GetHostEndpoint), getHealth(s.GetHostEndpoint))
}

func getPlaces(endpoint func() (hostcall.Endpoint, error)) ports.OpenPlace {
	return func(vaultID string) (host.PlaceSearch, error) {
		found, err := endpoint()
		if err != nil {
			return nil, err
		}
		return host.NewSearchClient(found).With(hostdomain.VaultID(vaultID)), nil
	}
}

func getHealth(endpoint func() (hostcall.Endpoint, error)) sourcehealth.OpenHealth {
	return func() (*health.Client, error) {
		found, err := endpoint()
		if err != nil {
			return nil, err
		}
		return health.NewClient(found), nil
	}
}

func mount(s *server.Server, queue host.InferenceQueue, open ports.OpenModels, places ports.OpenPlace, reports sourcehealth.OpenHealth) error {
	embedSrv := newServer(profilefiles.GetDefaultDirectory(s.GetDataDir), open, openLocal(s, queue, modelprocess.NewModelSessions(s, console.Report)), queue)
	s.SetUpdateConfig(func(values map[string]string) {
		embedSrv.Update(values)
	})
	searchsource.Mount(s, newHandler(embedSrv, places, sourcehealth.New(reports, console.Report)))
	// gomutants:disable-next-line STATEMENT_REMOVE reason="server shutdown callback closes internal embedSrv state"
	s.AddCloser(embedSrv.Close)
	return nil
}
