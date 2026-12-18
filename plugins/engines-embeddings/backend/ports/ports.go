// Package ports declares what the use cases of the embeddings plugin ask of the machine, the model
// and the host.
package ports

import (
	"context"
	"errors"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"

	"github.com/jiva-studio/numen/plugins/engines-embeddings/backend/domain/model"
)

// Embedder is a model that turns texts into vectors.
type Embedder interface {
	Embed(ctx context.Context, texts []string) ([][]float32, error)
	Concurrency() int
	Close() error
}

// Machine is the process the server runs in.
type Machine interface {
	SetMaxProcs(count int)
}

// ProfileSource reads the model profiles. It returns the profiles it could read together with the
// error that kept it from reading the shipped ones. A user file that cannot be read is skipped and
// handed to report.
type ProfileSource interface {
	Load(report func(file string, err error)) (*model.Profiles, error)
}

// Environment is what the process environment sets for the model.
type Environment interface {
	GetOverrides() model.Overrides
}

// ModelCatalog resolves the local model the settings name.
type ModelCatalog interface {
	// Reload reads the profiles again.
	Reload()
	// Choose resolves the model of name, the one the environment names or the default when name is
	// empty, and reports whether the model to open changed.
	Choose(name string) (isChanged bool)
	// GetModel returns the model last resolved.
	GetModel() (model.ModelInfo, model.LocalModel)
	// GetError returns the error of the last choice.
	GetError() error
}

// OpenEmbedder loads the model a server embeds with.
type OpenEmbedder func(ctx context.Context, info model.ModelInfo, local model.LocalModel) (Embedder, error)

// Models is the model API of the host: the connections the plugin holds decide which service answers.
type Models interface {
	// Embed returns one vector per text. A query is embedded as a person's action and a document in the
	// background.
	Embed(ctx context.Context, role model.Role, texts []string) ([][]float32, error)
	// GetEmbeddingProfile returns how the first row of the settings that answers embeds: its model, the
	// source and pooling of the model, the prefixes of a query and a document, the width of a vector and
	// the longest text in tokens.
	GetEmbeddingProfile(ctx context.Context) (model.ConnectionProfile, error)
}

// Clock reads the time of this machine.
type Clock interface {
	Now() time.Time
}

// OpenModels connects to the model API of the host.
type OpenModels func() (Models, error)

// ErrNoConnection is the failure of a call while the settings of the plugin name no connection. Its text is
// what a person reads in the notice of the indexing.
var ErrNoConnection = errors.New("choose a connection in the settings of Vector Embeddings")

// ConnectionError is the failure of a call that no connection answered: the plugin has none, every
// one failed, or one refused the request. Its text names each connection and the reason.
type ConnectionError struct {
	Err error
}

// Error returns the text that names the connections and the reasons.
func (e ConnectionError) Error() string {
	return e.Err.Error()
}

// Unwrap returns the cause of the failure.
func (e ConnectionError) Unwrap() error {
	return e.Err
}

// LimitReachedError is the failure of a call that every connection refused as rate limited, each with the wait
// its service asked for: no connection answers before Until. Err names the connections and the reasons.
type LimitReachedError struct {
	Until time.Time
	Err   error
}

// Error returns the text that names the connections and the reasons.
func (e LimitReachedError) Error() string {
	return e.Err.Error()
}

// Unwrap returns the cause of the failure.
func (e LimitReachedError) Unwrap() error {
	return e.Err
}

// ErrClosed is the error of a batch that meets a closed embedder.
var ErrClosed = errors.New("the embedder is closed")

// EmbedTexts returns one vector per text, made for the role the texts are used in.
type EmbedTexts func(ctx context.Context, role model.Role, texts []string) ([][]float32, error)

// OpenPlace returns the search of the core index in the vault of the given identity.
type OpenPlace func(vaultID string) (host.PlaceSearch, error)
