// Package archive coordinates the history of one vault.
package archive

import (
	"context"
	"sync"

	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/domain/conversation"
	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/ports"
)

// Archive serializes catalogue reads and commits within the plugin process.
type Archive struct {
	vaultID string
	records ports.Records
	clock   ports.Clock
	mu      sync.Mutex
	changed chan struct{}
	active  map[string]string
}

func New(vaultID string, records ports.Records, clock ports.Clock) *Archive {
	return &Archive{mu: sync.Mutex{}, vaultID: vaultID, records: records, clock: clock, changed: make(chan struct{}), active: map[string]string{}}
}

func (a *Archive) notify() {
	close(a.changed)
	a.changed = make(chan struct{})
}

func (a *Archive) save(ctx context.Context, catalogue conversation.Catalogue, position int, turn conversation.Turn) error {
	catalogue.Revision++
	turn.Summary.Revision = catalogue.Revision
	chat := catalogue.Chats[turn.Summary.ChatID]
	chat.Summary = turn.Summary
	if position == len(chat.Turns) {
		chat.Turns = append(chat.Turns, turn.Reference)
	}
	catalogue.Chats[chat.Summary.ChatID] = chat
	defer a.notify()
	return a.records.SaveTurn(ctx, catalogue, position, turn)
}

// Watch returns the latest catalogue revision when it differs from the caller's revision.
func (a *Archive) Watch(ctx context.Context, revision uint64) (uint64, error) {
	for {
		a.mu.Lock()
		catalogue, err := a.records.ReadCatalogue(ctx)
		changed := a.changed
		a.mu.Unlock()
		if err != nil {
			return 0, err
		}
		if catalogue.Revision != revision {
			return catalogue.Revision, nil
		}
		select {
		case <-ctx.Done():
			return 0, ctx.Err()
		case <-changed:
		}
	}
}

func (a *Archive) Rename(ctx context.Context, id, title string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if !conversation.IsID(id) || conversation.GetTitle(title) == "" {
		return conversation.ErrInvalid
	}
	catalogue, err := a.records.ReadCatalogue(ctx)
	if err != nil {
		return err
	}
	chat, ok := catalogue.Chats[id]
	if !ok {
		return conversation.ErrMissing
	}
	if chat.Summary.Title == title {
		return nil
	}
	pos := len(chat.Turns) - 1
	turn, err := a.records.ReadTurn(ctx, id, pos, false)
	if err != nil {
		return err
	}
	turn.Summary.Title = title
	turn.Summary.LastModifiedAt = a.clock.Now().UTC()
	return a.save(ctx, catalogue, pos, turn)
}

func (a *Archive) Delete(ctx context.Context, id string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if !conversation.IsID(id) {
		return conversation.ErrInvalid
	}
	catalogue, err := a.records.ReadCatalogue(ctx)
	if err != nil {
		return err
	}
	if catalogue.Deleted[id] {
		return nil
	}
	if _, ok := catalogue.Chats[id]; !ok {
		return conversation.ErrMissing
	}
	delete(catalogue.Chats, id)
	delete(a.active, id)
	catalogue.Deleted[id] = true
	catalogue.Revision++
	defer a.notify()
	return a.records.DeleteChat(ctx, catalogue, id)
}
