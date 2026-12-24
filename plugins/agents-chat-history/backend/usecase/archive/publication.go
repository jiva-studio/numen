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

// The catalog and deletion markers are the durable queue. A generation starts
// with no acknowledgments, including after a restart or an index rebuild.
type publicationQueue struct {
	source     publicationSource
	index      ports.Index
	isEnabled  bool
	needsClear bool
	mu         sync.Mutex
	generation uint64
	changed    chan struct{}
	cancel     context.CancelFunc
	accepted   map[string]publicationState
}

type publicationSource struct {
	readCatalog func(context.Context) (conversation.Catalog, error)
	vaultID     string
	records     ports.Records
	mu          *sync.Mutex
	done        <-chan struct{}
}

type publicationState struct {
	seenRevision uint64
	revision     uint64
	title        string
	nextTurn     int
	hasQuestion  bool
	isDeleted    bool
}

type publication ports.Publication

func newPublicationQueue(a *Archive) *publicationQueue {
	source := publicationSource{vaultID: a.vaultID, records: a.records, mu: &a.mu, done: a.done, readCatalog: a.readCatalog}
	return &publicationQueue{source: source, index: nil, isEnabled: false, needsClear: false, mu: sync.Mutex{}, generation: 0,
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
	if !job.IsDeleted && len(job.Fragments) == 0 {
		return nil
	}
	err := publish(ctx, job)
	if errors.Is(err, conversation.ErrConflict) {
		q.forget(job)
	}
	return err
}

func (q *publicationQueue) forget(job publication) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.generation == job.Generation {
		delete(q.accepted, job.ChatID)
	}
}

func (q *publicationQueue) start(ctx context.Context) (context.Context, context.CancelFunc) {
	q.mu.Lock()
	defer q.mu.Unlock()
	ctx, q.cancel = context.WithCancel(ctx)
	select {
	case <-q.source.done:
		q.cancel()
	default:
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
		if catalog.Deleted[id] && !accepted[id].isDeleted {
			job := publication{VaultID: q.source.vaultID, ChatID: id, Generation: generation,
				BaseRevision: accepted[id].revision, Revision: catalog.Revision, IsDeleted: true, Fragments: nil}
			return job, publicationState{seenRevision: catalog.Revision, revision: catalog.Revision,
				title: "", nextTurn: 0, hasQuestion: false, isDeleted: true}, nil
		}
	}
	return q.getNextChat(ctx, catalog, generation, accepted)
}

func (q *publicationQueue) getNextChat(ctx context.Context, catalog conversation.Catalog, generation uint64, accepted map[string]publicationState) (publication, publicationState, error) {
	for _, id := range slices.Sorted(maps.Keys(catalog.Chats)) {
		chat := catalog.Chats[id]
		state := accepted[id]
		if state.seenRevision == chat.Summary.Revision {
			continue
		}
		if state.isDeleted || state.seenRevision > chat.Summary.Revision || state.nextTurn > len(chat.Turns) {
			return publication{}, publicationState{}, conversation.ErrConflict
		}
		job := publication{VaultID: q.source.vaultID, ChatID: id, Generation: generation,
			BaseRevision: state.revision, Revision: chat.Summary.Revision, IsDeleted: false, Fragments: nil}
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
		delete(q.accepted, job.ChatID)
		return conversation.ErrConflict
	}
	q.accepted[job.ChatID] = state
	return nil
}

func isCurrentPublication(job publication, catalog conversation.Catalog) bool {
	if job.IsDeleted {
		return catalog.Deleted[job.ChatID]
	}
	chat, ok := catalog.Chats[job.ChatID]
	return ok && chat.Summary.Revision == job.Revision
}
