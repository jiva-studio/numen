// Package service is the backend of the embeddings plugin.
package service

import (
	"context"

	modelprocess "github.com/jiva-studio/numen/libs/plugin/sdk-go/process"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/health"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	hostdomain "github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/searchsource"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/server"
	"github.com/jiva-studio/numen/libs/shared/onnx"
	"github.com/jiva-studio/numen/plugins/engines-embeddings/backend/domain/model"
	"github.com/jiva-studio/numen/plugins/engines-embeddings/backend/internal/adapter/console"
	"github.com/jiva-studio/numen/plugins/engines-embeddings/backend/internal/adapter/engine"
	"github.com/jiva-studio/numen/plugins/engines-embeddings/backend/internal/adapter/environment"
	"github.com/jiva-studio/numen/plugins/engines-embeddings/backend/internal/adapter/hostmodel"
	"github.com/jiva-studio/numen/plugins/engines-embeddings/backend/internal/adapter/process"
	"github.com/jiva-studio/numen/plugins/engines-embeddings/backend/internal/adapter/profilefiles"
	"github.com/jiva-studio/numen/plugins/engines-embeddings/backend/internal/adapter/sourcehealth"
	"github.com/jiva-studio/numen/plugins/engines-embeddings/backend/ports"
	"github.com/jiva-studio/numen/plugins/engines-embeddings/backend/usecase/serving"
)

func newLocalModelOpener(library *onnx.Library, fetch engine.Fetch, queue host.InferenceQueue, sessions *modelprocess.ModelSessions) ports.OpenEmbedder {
	// gomutants:disable-next-line RETURN_ZERO reason="production opener wraps engine.Open with native ONNX runtime"
	return func(ctx context.Context, info model.ModelInfo, local model.LocalModel) (ports.Embedder, error) {
		if local.Provider == "" {
			local.Provider = string(onnx.GetProvider(sessions.GetCompute().Provider))
		}
		emb, err := engine.Open(ctx, library, info, local, fetch, queue)
		// gomutants:disable-next-line CONDITIONALS_NEGATION,BRANCH_IF reason="production opener wraps engine.Open with native ONNX runtime"
		if err != nil {
			// gomutants:disable-next-line RETURN_ERROR_NIL reason="production opener wraps engine.Open with native ONNX runtime"
			return nil, err
		}
		// gomutants:disable-next-line RETURN_ZERO reason="production opener wraps engine.Open with native ONNX runtime"
		return activeEmbedder{Embedder: emb, release: sessions.Track(ctx, map[string]string{"Embeddings": onnx.GetProviderTitle(emb.Provider)})}, nil
	}
}

// localModel is how the server finds and opens the model of this machine.
type localModel struct {
	catalog ports.ModelCatalog
	open    ports.OpenEmbedder
}

func newServer(open ports.OpenModels, fetch engine.Fetch, queue host.InferenceQueue, sessions *modelprocess.ModelSessions) *serving.Server {
	local := chooseLocalModel(localModel{
		catalog: serving.NewCatalog(profilefiles.GetDefaultDirectory(), environment.Variables{}, console.Report),
		open:    newLocalModelOpener(onnx.NewLibrary(), fetch, queue, sessions),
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
// model closes with s. The model API, the index and the list of health items of the host are the ones
// the environment names.
func Mount(s *server.Server) error {
	return mount(s, host.NewInferenceQueue(s.GetHostEndpoint), hostmodel.OpenFromEnvironment, getPlaces(host.NewSearchClientFromEnv), health.NewClientFromEnv)
}

func getPlaces(connect func() (*host.SearchClient, error)) ports.OpenPlace {
	return func(vaultID string) (host.PlaceSearch, error) {
		client, err := connect()
		if err != nil {
			return nil, err
		}
		return client.With(hostdomain.VaultID(vaultID)), nil
	}
}

func mount(s *server.Server, queue host.InferenceQueue, open ports.OpenModels, places ports.OpenPlace, reports sourcehealth.OpenHealth) error {
	embedSrv := newServer(open, getModelFetch(s), queue, modelprocess.NewModelSessions(s, console.Report))
	s.SetUpdateConfig(func(values map[string]string) {
		embedSrv.Update(values)
	})
	searchsource.Mount(s, newHandler(embedSrv, places, sourcehealth.New(reports, console.Report)))
	// gomutants:disable-next-line STATEMENT_REMOVE reason="server shutdown callback closes internal embedSrv state"
	s.AddCloser(embedSrv.Close)
	return nil
}

func getModelFetch(s *server.Server) engine.Fetch {
	return engine.Fetch{
		Dependency: func(ctx context.Context, id string) (string, error) {
			endpoint, err := s.GetHostEndpoint()
			if err != nil {
				return "", err
			}
			return host.NewDependencyClient(endpoint).FetchDependency(ctx, id)
		},
		File: func(ctx context.Context, address, sum string) (string, error) {
			endpoint, err := s.GetHostEndpoint()
			if err != nil {
				return "", err
			}
			return host.NewDependencyClient(endpoint).FetchModelFile(ctx, address, sum)
		},
	}
}

type activeEmbedder struct {
	ports.Embedder
	release func()
}

func (m activeEmbedder) Close() error {
	defer m.release()
	return m.Embedder.Close()
}
