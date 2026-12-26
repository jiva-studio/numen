// Package archive coordinates the history of one vault.
package archive

import (
	"context"
	"sync"
	"time"

	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/domain/conversation"
	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/domain/retention"
	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/ports"
)

// Archive serializes catalog reads and commits within the plugin process.
type Archive struct {
	vaultID string
	records ports.Records
	clock   ports.Clock
	mu      sync.Mutex
	changed chan struct{}
	done    chan struct{}
	active  map[string]activeRun
	policy  retention.Policy
	isOpen  bool
	report  func(chatID string, err error)
	skipped map[string]bool
}

type activeRun struct {
	runID         string
	isInterrupted bool
}

func New(vaultID string, records ports.Records, clock ports.Clock) *Archive {
	return &Archive{mu: sync.Mutex{}, vaultID: vaultID, records: records, clock: clock, changed: make(chan struct{}), done: nil, active: map[string]activeRun{}, policy: retention.Policy{}, isOpen: false, report: nil, skipped: map[string]bool{}}
}

// NewWithRetention opens a vault with its confirmed retention policy.
func NewWithRetention(vaultID string, records ports.Records, clock ports.Clock, policy retention.Policy) *Archive {
	a := New(vaultID, records, clock)
	a.policy = policy
	return a
}

// SetReport receives each chat that expiry leaves in place because its record cannot be read.
func (a *Archive) SetReport(report func(chatID string, err error)) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.report = report
}

func (a *Archive) reportSkipped(id string, err error) {
	if a.report == nil || a.skipped[id] {
		return
	}
	a.skipped[id] = true
	a.report(id, err)
}

func (a *Archive) notify() {
	close(a.changed)
	a.changed = make(chan struct{})
}

func (a *Archive) save(ctx context.Context, catalog conversation.Catalog, position int, turn conversation.Turn) error {
	turn.Summary.Revision = catalog.Revision + 1
	defer a.notify()
	return a.records.SaveTurn(ctx, catalog, position, turn)
}

// Watch returns the latest catalog revision when it differs from the caller's revision.
func (a *Archive) Watch(ctx context.Context, revision uint64) (uint64, error) {
	for {
		a.mu.Lock()
		catalog, err := a.readCatalog(ctx)
		changed := a.changed
		var tick <-chan time.Time
		if err == nil && catalog.Revision == revision && a.policy != (retention.Policy{}) {
			tick = a.clock.StartTimer(time.Minute)
		}
		a.mu.Unlock()
		if err != nil {
			return 0, err
		}
		if catalog.Revision != revision {
			return catalog.Revision, nil
		}
		select {
		case <-ctx.Done():
			return 0, ctx.Err()
		case <-a.done:
			return 0, context.Canceled
		case <-changed:
		case <-tick:
		}
	}
}

func (a *Archive) Rename(ctx context.Context, id, title string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if !conversation.IsID(id) || conversation.GetTitle(title) == "" {
		return conversation.ErrInvalid
	}
	catalog, err := a.readCatalog(ctx)
	if err != nil {
		return err
	}
	chat, ok := catalog.Chats[id]
	if !ok {
		return conversation.ErrMissing
	}
	if chat.Summary.Title == title {
		return nil
	}
	pos := len(chat.Turns) - 1
	turn, err := a.records.ReadTurn(ctx, id, pos)
	if err != nil {
		return err
	}
	turn.Summary.Title = title
	turn.Summary.LastModifiedAt = a.clock.Now().UTC()
	return a.save(ctx, catalog, pos, turn)
}

func (a *Archive) Delete(ctx context.Context, id string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if !conversation.IsID(id) {
		return conversation.ErrInvalid
	}
	catalog, err := a.records.ReadCatalog(ctx)
	if err != nil {
		return err
	}
	if catalog.Deleted[id] {
		delete(a.active, id)
		return nil
	}
	if _, ok := catalog.Chats[id]; !ok {
		return conversation.ErrMissing
	}
	return deleteChat(ctx, a, &catalog, id)
}

func deleteChat(ctx context.Context, a *Archive, catalog *conversation.Catalog, id string) error {
	delete(catalog.Chats, id)
	catalog.Deleted[id] = true
	catalog.Revision++
	defer a.notify()
	if err := a.records.DeleteChat(ctx, *catalog, id); err != nil {
		return err
	}
	delete(a.active, id)
	return nil
}
