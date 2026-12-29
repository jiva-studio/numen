package archive

import (
	"context"
	"errors"
	"maps"
	"slices"
	"sync"

	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/domain/conversation"
	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/ports"
)

type clearStatus uint8

const (
	clearNone clearStatus = iota
	clearPending
	clearInProgress
)

// The catalog and deleted chat IDs are the durable queue. A generation starts
// with no acknowledgments, including after a restart or an index rebuild.
type publicationQueue struct {
	source      publicationSource
	index       ports.Index
	isEnabled   bool
	clearStatus clearStatus
	mu          sync.Mutex
	generation  uint64
	changed     chan struct{}
	cancel      context.CancelFunc
	accepted    map[string]publicationState
}

type publicationSource struct {
	readCatalog func(context.Context) (conversation.Catalog, error)
	vaultID     string
	records     ports.Records
	mu          *sync.Mutex
}

// turns are the published turns, the one that has only its question included. isWithdrawn is set once the index
// removed what an earlier revision of the chat published.
type publicationState struct {
	turns        []conversation.Reference
	seenRevision uint64
	title        string
	nextTurn     int
	hasQuestion  bool
	isWithdrawn  bool
}

// isEmpty reports whether the index has nothing of the chat.
func (s publicationState) isEmpty() bool { return s.isWithdrawn && s.title == "" }

// isStartOf reports whether the chat begins with the published turns. Turns of another device can come between them.
func (s publicationState) isStartOf(chat conversation.Chat) bool {
	return len(s.turns) <= len(chat.Turns) && slices.Equal(s.turns, chat.Turns[:len(s.turns)])
}

type publication ports.Publication

func newPublicationQueue(a *Archive) *publicationQueue {
	source := publicationSource{vaultID: a.vaultID, records: a.records, mu: &a.mu, readCatalog: a.readCatalog}
	return &publicationQueue{source: source, index: nil, isEnabled: false, clearStatus: clearNone, mu: sync.Mutex{}, generation: 0,
		changed: make(chan struct{}), cancel: nil, accepted: nil}
}

func (q *publicationQueue) setGeneration(generation uint64) {
	if q.cancel != nil {
		q.cancel()
	}
	q.reset(generation)
}

func (q *publicationQueue) reset(generation uint64) {
	q.generation = generation
	close(q.changed)
	q.changed = make(chan struct{})
	q.accepted = make(map[string]publicationState)
}

func (q *publicationQueue) publishNext(ctx context.Context, publish func(context.Context, publication) error) (bool, error) {
	job, state, err := q.getNext(ctx)
	if err != nil || job.ChatID == "" {
		return false, err
	}
	if err := ctx.Err(); err != nil {
		return false, err
	}
	if err := q.send(ctx, publish, job); err != nil {
		return false, err
	}
	return true, q.acknowledge(ctx, job, state)
}

func (q *publicationQueue) send(ctx context.Context, publish func(context.Context, publication) error, job publication) error {
	if !job.IsDeleted && len(job.Sources) == 0 {
		return nil
	}
	err := publish(ctx, job)
	if errors.Is(err, conversation.ErrConflict) {
		q.mu.Lock()
		defer q.mu.Unlock()
		if q.generation == job.Generation {
			delete(q.accepted, job.ChatID)
			if job.IsDeleted {
				// The index refuses the withdrawal of a chat it has at a newer revision, published after an earlier one.
				q.accepted[job.ChatID] = getWithdrawnState(job.Revision)
			}
		}
	}
	return err
}

func (q *publicationQueue) start(ctx context.Context) (context.Context, context.CancelFunc) {
	q.mu.Lock()
	defer q.mu.Unlock()
	ctx, q.cancel = context.WithCancel(ctx)
	if q.clearStatus == clearInProgress {
		q.cancel()
	}
	return ctx, q.cancel
}

func (q *publicationQueue) getNext(ctx context.Context) (publication, publicationState, error) {
	q.mu.Lock()
	generation, accepted := q.generation, maps.Clone(q.accepted)
	q.mu.Unlock()
	if generation == 0 {
		return publication{}, publicationState{}, nil
	}
	a := q.source
	a.mu.Lock()
	defer a.mu.Unlock()
	catalog, err := a.readCatalog(ctx)
	if err != nil {
		return publication{}, publicationState{}, err
	}
	return q.getNextDeletion(ctx, catalog, generation, accepted)
}

func (q *publicationQueue) getNextDeletion(ctx context.Context, catalog conversation.Catalog, generation uint64, accepted map[string]publicationState) (publication, publicationState, error) {
	for _, id := range slices.Sorted(maps.Keys(catalog.Deleted)) {
		state := accepted[id]
		chat, hasReturned := catalog.Chats[id]
		if hasReturned && !state.isWithdrawn {
			job, state := q.getWithdrawal(id, generation, chat.Summary.Revision-1)
			return job, state, nil
		}
		if !hasReturned && !state.isEmpty() {
			job, state := q.getWithdrawal(id, generation, catalog.Revision)
			return job, state, nil
		}
	}
	return q.getNextChat(ctx, catalog, generation, accepted)
}

func (q *publicationQueue) getWithdrawal(id string, generation, revision uint64) (publication, publicationState) {
	job := publication{VaultID: q.source.vaultID, ChatID: id, Generation: generation,
		Revision: revision, IsDeleted: true, Sources: nil}
	return job, getWithdrawnState(revision)
}

func getWithdrawnState(revision uint64) publicationState {
	return publicationState{turns: nil, seenRevision: revision, title: "", nextTurn: 0, hasQuestion: false, isWithdrawn: true}
}

func (q *publicationQueue) getNextChat(ctx context.Context, catalog conversation.Catalog, generation uint64, accepted map[string]publicationState) (publication, publicationState, error) {
	for _, id := range slices.Sorted(maps.Keys(catalog.Chats)) {
		chat := catalog.Chats[id]
		state := accepted[id]
		if state.seenRevision == chat.Summary.Revision {
			continue
		}
		if state.seenRevision > chat.Summary.Revision {
			return publication{}, publicationState{}, conversation.ErrConflict
		}
		if !state.isStartOf(chat) {
			job, state := q.getWithdrawal(id, generation, chat.Summary.Revision-1)
			return job, state, nil
		}
		job := publication{VaultID: q.source.vaultID, ChatID: id, Generation: generation,
			Revision: chat.Summary.Revision, IsDeleted: false, Sources: nil}
		if err := readChanges(ctx, q.source.records, chat, &job, &state); err != nil {
			return publication{}, publicationState{}, err
		}
		return job, state, nil
	}
	return publication{}, publicationState{}, nil
}

func (q *publicationQueue) acknowledge(ctx context.Context, job publication, state publicationState) error {
	q.mu.Lock()
	defer q.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return err
	}
	if job.Generation != q.generation {
		return conversation.ErrConflict
	}
	a := q.source
	a.mu.Lock()
	defer a.mu.Unlock()
	catalog, err := a.readCatalog(ctx)
	if err != nil {
		return err
	}
	if !isCurrentPublication(job, catalog) {
		if _, exists := catalog.Chats[job.ChatID]; exists && !job.IsDeleted {
			q.accepted[job.ChatID] = state
		}
		return conversation.ErrConflict
	}
	q.accepted[job.ChatID] = state
	return nil
}

func isCurrentPublication(job publication, catalog conversation.Catalog) bool {
	chat, ok := catalog.Chats[job.ChatID]
	if job.IsDeleted {
		return !ok || chat.Summary.Revision > job.Revision
	}
	return ok && chat.Summary.Revision == job.Revision
}
