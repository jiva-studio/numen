package serving

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/cache"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/plugins/engines-embeddings/backend/domain/model"
	"github.com/jiva-studio/numen/plugins/engines-embeddings/backend/internal/adapter/console"
	"github.com/jiva-studio/numen/plugins/engines-embeddings/backend/internal/adapter/environment"
	"github.com/jiva-studio/numen/plugins/engines-embeddings/backend/internal/adapter/mockembedder"
	"github.com/jiva-studio/numen/plugins/engines-embeddings/backend/internal/adapter/process"
	"github.com/jiva-studio/numen/plugins/engines-embeddings/backend/internal/adapter/profilefiles"
	"github.com/jiva-studio/numen/plugins/engines-embeddings/backend/ports"
)

type grantedTurn struct{}

func (grantedTurn) Release() error { return nil }

func (grantedTurn) WatchWaiting() <-chan struct{} { return nil }

func grantTurn(context.Context, host.Work) (host.Turn, error) { return grantedTurn{}, nil }

func newEmbeddingServer() *Server {
	return newServerWith()
}

func newEmbeddingServerWith(open ports.OpenModels) *Server {
	return newServerWith(func(p *Ports) { p.OpenModels = open })
}

func newServerWith(edits ...func(p *Ports)) *Server {
	return New(getTestPorts(edits...))
}

func getTestPorts(edits ...func(p *Ports)) Ports {
	var p Ports
	report := func(what string, err error) { p.Report(what, err) }
	p = Ports{
		Queue: grantTurn, Machine: process.Process{},
		Catalog: NewCatalog(profilefiles.GetDefaultDirectory(cache.GetDataDir), environment.Variables{}, report),
		OpenLocal: func(context.Context, model.ModelInfo, model.LocalModel) (ports.Embedder, error) {
			return mockembedder.Embedder{}, nil
		},
		OpenModels: nil,
		Report:     console.Report,
	}
	for _, edit := range edits {
		edit(&p)
	}
	return p
}

func withMock(logPath string) func(p *Ports) {
	return func(p *Ports) {
		p.Catalog = mockembedder.Catalog{}
		p.OpenLocal = mockembedder.Opener{LogPath: logPath}.Open
	}
}

func withOpenLocal(open ports.OpenEmbedder) func(p *Ports) {
	return func(p *Ports) { p.OpenLocal = open }
}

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
