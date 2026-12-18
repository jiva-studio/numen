// Package models lists the models a task of the agent can chat with: every model of every connection that
// serves llm.chat.
package models

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/jiva-studio/numen/plugins/agents-numen/backend/conversation"
	"github.com/jiva-studio/numen/plugins/agents-numen/backend/ports"
)

// Option is one model a task can chat with. Value names the connection and the model, and Title reads
// "<connection> · <model>".
type Option struct {
	Value string
	Title string
}

// ConnectionLimit is how long the models of one connection may take to list; a connection that takes longer
// is left out of the listing, which is then partial.
const ConnectionLimit = 10 * time.Second

const maxConcurrentCatalogs = 4

// ModelList is the models a task can chat with. IsPartial marks a listing that left out a connection whose
// models could not be listed.
type ModelList struct {
	Options   []Option
	IsPartial bool
}

// Lister lists the models of the connections that serve llm.chat.
type Lister struct {
	models ports.Models
}

// NewLister returns a lister over the connections models lists.
func NewLister(models ports.Models) (*Lister, error) {
	if models == nil {
		return nil, errors.New("a lister needs the connections of llm.chat")
	}
	return &Lister{models: models}, nil
}

// ListOptions returns the models of each connection that serves llm.chat, the connections in their order
// and the models in the order the connection lists them. A connection with no field of models is left out,
// and so is one whose models cannot be listed within ConnectionLimit, which makes the listing partial.
func (l *Lister) ListOptions(ctx context.Context) (ModelList, error) {
	connections, err := l.models.ListConnections(ctx)
	if err != nil {
		return ModelList{}, err
	}
	results := l.listModelCatalogs(ctx, connections)
	if err := ctx.Err(); err != nil {
		return ModelList{}, err
	}
	listing := ModelList{Options: []Option{}, IsPartial: false}
	for i, result := range results {
		if result.err != nil {
			listing.IsPartial = true
			continue
		}
		one := connections[i]
		for _, model := range result.options {
			title := model.Title
			if title == "" {
				title = model.ID
			}
			listing.Options = append(listing.Options, Option{
				Value: conversation.WriteChoice(conversation.Choice{ConnectionID: one.ID, ModelID: model.ID}),
				Title: one.Name + " · " + title,
			})
		}
	}
	return listing, nil
}

type catalogResult struct {
	options []conversation.ModelOption
	err     error
}

func (l *Lister) listModelCatalogs(ctx context.Context, connections []conversation.ChatConnection) []catalogResult {
	results := make([]catalogResult, len(connections))
	slots := make(chan struct{}, maxConcurrentCatalogs)
	var reads sync.WaitGroup
schedule:
	for i, one := range connections {
		if one.ModelField == "" {
			continue
		}
		select {
		case <-ctx.Done():
			break schedule
		case slots <- struct{}{}:
		}
		reads.Go(func() {
			defer func() { <-slots }()
			options, err := l.listModels(ctx, one)
			results[i] = catalogResult{options: options, err: err}
		})
	}
	reads.Wait()
	return results
}

func (l *Lister) listModels(ctx context.Context, chat conversation.ChatConnection) ([]conversation.ModelOption, error) {
	ctx, cancel := context.WithTimeout(ctx, ConnectionLimit)
	defer cancel()
	return l.models.ListModels(ctx, chat)
}
