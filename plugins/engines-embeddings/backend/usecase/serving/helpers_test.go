package serving

import (
	"context"
	"errors"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/hosttest"
	"os"
	"path/filepath"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/cache"
	"github.com/jiva-studio/numen/plugins/engines-embeddings/backend/domain/model"
	"github.com/jiva-studio/numen/plugins/engines-embeddings/backend/internal/adapter/console"
	"github.com/jiva-studio/numen/plugins/engines-embeddings/backend/internal/adapter/environment"
	"github.com/jiva-studio/numen/plugins/engines-embeddings/backend/internal/adapter/mockembedder"
	"github.com/jiva-studio/numen/plugins/engines-embeddings/backend/internal/adapter/process"
	"github.com/jiva-studio/numen/plugins/engines-embeddings/backend/internal/adapter/profilefiles"
	"github.com/jiva-studio/numen/plugins/engines-embeddings/backend/ports"
)

func newEmbeddingServer() *Server {
	return newServerWith()
}

func newEmbeddingServerWith(open ports.OpenModels) *Server {
	return newServerWith(func(p *Ports) { p.OpenModels = open })
}

// newServerWith returns a server of the ports of the plugin, with the edits applied to them.
func newServerWith(edits ...func(p *Ports)) *Server {
	return New(getTestPorts(edits...))
}

func getTestPorts(edits ...func(p *Ports)) Ports {
	p := Ports{
		Queue: hosttest.NewQueue().EnqueueWork, Machine: process.Process{},
		Profiles:    profilefiles.GetDefaultDirectory(),
		Environment: environment.Variables{},
		OpenLocal: func(context.Context, model.ModelInfo, model.LocalModel) (ports.Embedder, error) {
			return mockembedder.Embedder{}, nil
		},
		NewMock:    func(logPath string) ports.Embedder { return mockembedder.Embedder{LogPath: logPath} },
		OpenModels: nil,
		Report:     console.Report,
	}
	for _, edit := range edits {
		edit(&p)
	}
	return p
}

func withOpenLocal(open ports.OpenEmbedder) func(p *Ports) {
	return func(p *Ports) { p.OpenLocal = open }
}

// getOpenedLocal returns the local model the server opens for one batch.
func getOpenedLocal(t *testing.T, srv func(open ports.OpenEmbedder) *Server) model.LocalModel {
	t.Helper()
	var opened model.LocalModel
	s := srv(func(_ context.Context, _ model.ModelInfo, local model.LocalModel) (ports.Embedder, error) {
		opened = local
		return mockembedder.Embedder{}, nil
	})
	if _, err := s.EmbedTexts(t.Context(), model.RoleDocument, []string{"text"}); err != nil {
		t.Fatal(err)
	}
	return opened
}

func isPrecondition(err error) bool {
	var failure PreconditionError
	return errors.As(err, &failure)
}

func getModelInfoOf(t *testing.T, srv *Server) ModelInfo {
	t.Helper()
	info, err := srv.GetModelInfo(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	return info
}

func useProfileFolder(t *testing.T) string {
	t.Helper()
	data := t.TempDir()
	t.Setenv(cache.EnvDataDir, data)
	dir := filepath.Join(data, model.ProfilesFolder)
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	return dir
}
