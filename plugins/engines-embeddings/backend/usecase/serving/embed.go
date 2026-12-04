package serving

import (
	"context"
	"fmt"

	"github.com/jiva-studio/numen/plugins/engines-embeddings/backend/domain/chunking"
	"github.com/jiva-studio/numen/plugins/engines-embeddings/backend/domain/limits"
	"github.com/jiva-studio/numen/plugins/engines-embeddings/backend/domain/model"
)

// defaultPasses is the passes a model is taken to run when it names none.
const defaultPasses = 4

// PreconditionError is the failure of a call that the settings do not allow. Any other error of the
// server is a fault.
type PreconditionError struct {
	Err error
}

// Error returns the message of the failed precondition.
func (e PreconditionError) Error() string {
	return e.Err.Error()
}

// Unwrap returns the cause of the failed precondition.
func (e PreconditionError) Unwrap() error {
	return e.Err
}

// ModelInfo describes the model the server serves. Concurrency is the passes the index may take.
type ModelInfo struct {
	Name           string
	Dimensions     int
	MaxTokens      int
	Pooling        string
	From           string
	Concurrency    int
	FloorHint      float64
	MinChunkLength int
	ChunkTokens    int
	Handling       string
}

// GetRecipe is everything about the model that decides what a vector is, as one value: the provider, the
// name, the width, the token limit, the pooling and the handling. Two vectors of different recipes cannot be
// compared. The provider comes first: two places serving one name are two sets of vectors.
func (m ModelInfo) GetRecipe() string {
	return fmt.Sprintf("%s|%s|%d|%d|%s|%s", m.From, m.Name, m.Dimensions, m.MaxTokens, m.Pooling, m.Handling)
}

// GetModelInfo returns the model the server serves. It fails with a PreconditionError while the
// local model cannot be resolved, and while no connection answers for the model of the connections.
func (s *Server) GetModelInfo(ctx context.Context) (ModelInfo, error) {
	s.mu.Lock()
	if s.isConnectionLocked() {
		s.mu.Unlock()
		return s.getConnectionModelInfo(ctx)
	}
	minChunkLength, chunkTokens := s.minChunkLength, s.chunkTokens
	s.mu.Unlock()
	if err := s.local.getError(); err != nil {
		return ModelInfo{}, PreconditionError{Err: err}
	}
	info := s.local.getModel()
	passes := info.Concurrency
	if passes <= 0 {
		passes = defaultPasses
	}
	return ModelInfo{
		Name:           info.Name,
		Dimensions:     info.Dimensions,
		MaxTokens:      info.MaxTokens,
		Pooling:        info.Pooling,
		From:           info.From,
		Concurrency:    limits.GetIndexShare(passes),
		FloorHint:      info.FloorHint,
		MinChunkLength: minChunkLength,
		ChunkTokens:    chunking.ClampTokens(chunkTokens, info.MaxTokens),
		Handling:       getHandlingHash(info),
	}, nil
}

func getHandlingHash(info model.ModelInfo) string {
	if info.Handling.IsZero() {
		return ""
	}
	return info.Handling.Hash(info.MaxTokens)
}

// EmbedTexts returns one vector per text, made for the role. A local model reads the texts with the
// prefix its profile names for the role; a connection is given the prefixes of its profile. A call the
// settings do not allow fails with a PreconditionError.
func (s *Server) EmbedTexts(ctx context.Context, role model.Role, texts []string) ([][]float32, error) {
	if len(texts) == 0 {
		return nil, nil
	}

	s.mu.Lock()
	isConnection := s.isConnectionLocked()
	s.mu.Unlock()
	if isConnection {
		return s.embedThroughConnection(ctx, role, texts)
	}

	if err := s.local.getError(); err != nil {
		return nil, PreconditionError{Err: err}
	}
	return s.local.embed(ctx, role, texts)
}
