//go:build !android || cgo

package service

import (
	"context"
	"runtime"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	modelprocess "github.com/jiva-studio/numen/libs/plugin/sdk-go/process"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/server"
	"github.com/jiva-studio/numen/libs/shared/onnx"
	"github.com/jiva-studio/numen/plugins/engines-embeddings/backend/domain/model"
	"github.com/jiva-studio/numen/plugins/engines-embeddings/backend/internal/adapter/engine"
	"github.com/jiva-studio/numen/plugins/engines-embeddings/backend/ports"
)

func openLocal(s *server.Server, queue host.InferenceQueue, sessions *modelprocess.ModelSessions) ports.OpenEmbedder {
	return newLocalModelOpener(onnx.NewLibrary(), getModelFetch(s), queue, sessions)
}

func newLocalModelOpener(library *onnx.Library, fetch engine.Fetch, queue host.InferenceQueue, sessions *modelprocess.ModelSessions) ports.OpenEmbedder {
	return func(ctx context.Context, info model.ModelInfo, local model.LocalModel) (ports.Embedder, error) {
		local = limitToDevice(local, getDeviceLimits(runtime.GOOS))
		if local.Provider == "" {
			local.Provider = string(onnx.GetProvider(sessions.GetCompute().Provider))
		}
		emb, err := engine.Open(ctx, library, info, local, fetch, queue)
		if err != nil {
			return nil, err
		}
		return activeEmbedder{Embedder: emb, release: sessions.Track(ctx, map[string]string{"process.embeddings": onnx.GetProviderTitle(emb.Provider)})}, nil
	}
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
