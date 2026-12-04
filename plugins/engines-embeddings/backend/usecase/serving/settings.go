package serving

import (
	"github.com/jiva-studio/numen/plugins/engines-embeddings/backend/domain/chunking"
)

// The values of the setting source.
const (
	SourceLocal      = "local"
	SourceConnection = "connection"
)

// Update applies the settings values. The model the server serves follows them.
func (s *Server) Update(values map[string]string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.source = readSource(values)
	s.connection.reset()
	s.minChunkLength = chunking.ReadMinLength(values)
	if _, ok := values[chunking.TokensKey]; ok {
		s.chunkTokens = chunking.ReadTokens(values)
	}
	if s.isConnectionLocked() {
		s.local.unload(values)
	} else {
		s.local.update(values)
	}
}

func readSource(values map[string]string) string {
	if values["source"] == SourceConnection {
		return SourceConnection
	}
	return SourceLocal
}

func (s *Server) isConnectionLocked() bool {
	return s.source == SourceConnection
}
