// Package catalog keeps the list of models the program accepts and answers which depths of
// reasoning a model supports.
package catalog

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/cache"
	"github.com/jiva-studio/numen/plugins/agents-claude/backend/domain/reasoning"
	"github.com/jiva-studio/numen/plugins/agents-claude/backend/model"
	"github.com/jiva-studio/numen/plugins/agents-claude/backend/ports"
)

// Catalog lists models through a cache, one list per command line of the program.
type Catalog struct {
	lister ports.ModelLister
	lists  *cache.Cache[[]model.Model]
	report func(error)
}

// New creates a catalog that asks lister for the models and passes report the listing errors when
// List falls back. It keeps the list on disk, so a plugin that starts again within model.Lifetime reads it
// from there.
func New(lister ports.ModelLister, report func(error)) (*Catalog, error) {
	if lister == nil {
		return nil, errors.New("catalog: the model lister is required")
	}
	if report == nil {
		return nil, errors.New("catalog: the report function is required")
	}
	return &Catalog{
		lister: lister,
		lists: cache.New[[]model.Model](
			"models",
			cache.WithTTL(model.Lifetime),
			cache.WithTimeout(model.Timeout),
			cache.WithDisk(true),
		),
		report: report,
	}, nil
}

// Get returns the models the program on the command line lists.
func (c *Catalog) Get(ctx context.Context, command, env []string) ([]model.Model, error) {
	key := strings.Join(command, "\x00")
	cmdCopy := slices.Clone(command)
	envCopy := slices.Clone(env)
	list, _, err := c.lists.Get(ctx, key, func(ctx context.Context) ([]model.Model, error) {
		return c.lister.ListModels(ctx, cmdCopy, envCopy)
	})
	if err != nil {
		return nil, err
	}
	return list, nil
}

// List returns the models of the program. A program that is not installed, or does not answer, lists
// the fallback models and false.
func (c *Catalog) List(ctx context.Context, command string, extra, env []string) ([]model.Model, bool) {
	var list []model.Model
	var err error
	if command == "" {
		err = errors.New("the program is not installed")
	} else {
		list, err = c.Get(ctx, slices.Concat([]string{command}, extra), env)
	}
	if err != nil {
		c.report(err)
		return model.GetFallback(), false
	}
	return list, true
}

// GetReasoning returns the depth of reasoning a run of the model is given: the requested one when
// the model supports it, or when the model is not listed and the request is a known depth.
func (c *Catalog) GetReasoning(modelName, requested string) string {
	if modelName == "" {
		modelName = model.DefaultName
	}
	levels, isListed := c.findLevels(modelName)
	if isListed {
		return reasoning.Pick(levels, requested)
	}
	if reasoning.IsKnown(requested) {
		return requested
	}
	return ""
}

func (c *Catalog) findLevels(modelName string) ([]reasoning.Level, bool) {
	for _, list := range c.lists.Values() {
		for _, items := range list {
			if items.Value == modelName {
				return items.GetLevels(), true
			}
		}
	}
	return nil, false
}
