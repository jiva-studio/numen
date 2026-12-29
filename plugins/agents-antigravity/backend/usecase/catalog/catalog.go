// Package catalog keeps the models the Antigravity program lists, folded by reasoning level, and
// chooses the listed model that a model and a level of a row name.
package catalog

import (
	"context"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/cache"
	"github.com/jiva-studio/numen/plugins/agents-antigravity/backend/domain/reasoning"
	"github.com/jiva-studio/numen/plugins/agents-antigravity/backend/model"
)

const (
	// modelListLimit is under the 30 s the core waits for a list, so a slow program lists no model and stays usable.
	modelListLimit = 25 * time.Second
	listLifetime   = 10 * time.Minute
	failureBackoff = 30 * time.Second
)

// Lister lists the models of the program that command starts.
type Lister interface {
	List(ctx context.Context, command []string) ([]model.Model, error)
}

// Catalog keeps the last list of models each program gave.
type Catalog struct {
	lister Lister
	models *cache.Cache[[]model.Model]
}

// New returns a catalog that keeps the lists on disk, so a plugin that starts again within listLifetime
// reads them from there.
func New(lister Lister) *Catalog {
	return &Catalog{
		lister: lister,
		models: cache.New[[]model.Model](
			"models",
			cache.WithTimeout(modelListLimit),
			cache.WithFailureBackoff(failureBackoff),
			cache.WithTTL(listLifetime),
			cache.WithDisk(true),
		),
	}
}

// List returns the models the program lists, each family of levels as one model. A failed load lists
// none; while the cache waits to load again after a failure, it lists the last list it kept, or none.
func (c *Catalog) List(ctx context.Context, program string) []reasoning.Family {
	list := func(ctx context.Context) ([]model.Model, error) { return c.lister.List(ctx, []string{program}) }
	items, _, err := c.models.Get(ctx, program, list)
	if err != nil {
		return model.GroupFamilies(nil)
	}
	return model.GroupFamilies(items)
}

// ResolveModel returns the listed model that the model name and the reasoning level choose. The default
// model and a name that is no family stay as they are.
func (c *Catalog) ResolveModel(ctx context.Context, program, modelName, level string) string {
	if modelName == "" || modelName == model.DefaultName {
		return modelName
	}
	return reasoning.ResolveModel(c.List(ctx, program), modelName, level)
}
