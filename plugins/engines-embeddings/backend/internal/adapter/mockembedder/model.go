package mockembedder

import "github.com/jiva-studio/numen/plugins/engines-embeddings/backend/domain/model"

// The width of a mock vector: a part every text shares, and a part its words
// are placed in.
const (
	SharedDimensions = 64
	WordDimensions   = 2048
)

// Prefixes of the mock model, those of a model that tells a question from a passage. The mock
// vector does not depend on them, so a test can read what was sent without the search changing.
const (
	QueryPrefix    = "query: "
	DocumentPrefix = "passage: "
)

// GetModel returns the identity of the vectors the mock embedder answers with.
func GetModel() model.ModelInfo {
	return model.ModelInfo{
		Name:           "mock-embedding",
		Dimensions:     SharedDimensions + WordDimensions,
		MaxTokens:      512,
		Pooling:        model.PoolMean,
		From:           "mock",
		Concurrency:    1,
		FloorHint:      0,
		MinChunkLength: 0,
		ChunkTokens:    0,
		Handling:       model.InputFormat{QueryPrefix: QueryPrefix, DocumentPrefix: DocumentPrefix, File: "", Normalize: true, ExtraInputs: nil, Tokenizer: ""},
	}
}

// Catalog is the model catalog of a mock run: it holds the mock model whatever the settings name, and no
// profile can fail.
type Catalog struct{}

// Reload reads nothing.
func (Catalog) Reload() {}

// Choose keeps the mock model whatever name is given, so the model to open never changes.
func (Catalog) Choose(string) bool { return false }

// GetModel returns the mock model.
func (Catalog) GetModel() (model.ModelInfo, model.LocalModel) { return GetModel(), model.LocalModel{} }

// GetError returns no error.
func (Catalog) GetError() error { return nil }
