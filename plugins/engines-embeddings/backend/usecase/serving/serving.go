// Package serving decides which embedding model the plugin serves from its settings, the local one or
// the one a connection answers with, and embeds texts with it.
package serving

import (
	"context"
	"sync"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/plugins/engines-embeddings/backend/domain/chunking"
	"github.com/jiva-studio/numen/plugins/engines-embeddings/backend/domain/model"
	"github.com/jiva-studio/numen/plugins/engines-embeddings/backend/ports"
)

// Ports is what a server asks of the machine. Report writes a fault nothing else handles.
type Ports struct {
	Queue       host.InferenceQueue
	Machine     ports.Machine
	Profiles    ports.ProfileSource
	Environment ports.Environment
	OpenLocal   ports.OpenEmbedder
	NewMock     ports.NewMockEmbedder
	OpenModels  ports.OpenModels
	Report      func(what string, err error)
}

// localServer serves the model of this machine.
type localServer interface {
	// update applies the settings while the local model serves the embeddings.
	update(values map[string]string)
	// unload applies the settings while a connection serves the embeddings, and closes the loaded model.
	unload(values map[string]string)
	// getInfo returns the model and the passes of its loaded model. The error is the one of its profile;
	// the passes hold either way.
	getInfo() (model.ModelInfo, error)
	embed(ctx context.Context, role model.Role, texts []string) ([][]float32, error)
	close() error
}

// connectionProfiles reads the profile of the connection that answers for the plugin.
type connectionProfiles interface {
	// getProfile returns the profile and the model API that answers with it.
	getProfile(ctx context.Context) (model.ConnectionProfile, ports.Models, error)
	// reset forgets the profile, so that the next call reads it again.
	reset()
}

// Server serves one embedding model, a local one or the one a connection answers with, and follows the
// settings it is given.
type Server struct {
	mu             sync.Mutex
	local          localServer
	connection     connectionProfiles
	source         string
	chunkTokens    int
	minChunkLength int
}

// New returns a server with the model the environment names, or the default model.
func New(p Ports) *Server {
	return &Server{
		mu: sync.Mutex{},
		local:          newLocalModel(p),
		connection:     newConnectionSource(p.OpenModels),
		source:         SourceLocal,
		chunkTokens:    chunking.DefaultTokens,
		minChunkLength: chunking.DefaultMinLength,
	}
}

// Close ends the load of the local model and closes the loaded model.
func (s *Server) Close() error {
	return s.local.close()
}
