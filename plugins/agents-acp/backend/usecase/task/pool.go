package task

import (
	"context"
	"errors"
	"maps"
	"slices"
	"strings"
	"sync"
	"time"
)

// maxSessions is how many conversations the plugin keeps a session for.
const maxSessions = 8

// idleLimit is how long a kept session may go unused before it is closed.
const idleLimit = 30 * time.Minute

var errClosed = errors.New("the plugin is stopping")

// closer is a value the pool keeps: a forced close ends it while a turn still runs.
type closer interface {
	close(ctx context.Context, isForced bool) error
}

// entry is a value the pool holds for a key. A turn holds the token of turn while it runs. lastUsed and
// isGone are guarded by the lock of the pool.
type entry[T closer] struct {
	value    T
	key      string
	turn     chan struct{}
	lastUsed time.Time
	isGone   bool
}

func newEntry[T closer](value T, key string, now time.Time) *entry[T] {
	e := &entry[T]{value: value, key: key, turn: make(chan struct{}, 1), lastUsed: now, isGone: false}
	e.turn <- struct{}{}
	return e
}

// pool keeps the sessions of conversations by key. The errors of closing a session outside closeIdleConversations
// and close are kept until one of them returns them: a task does not fail on the session of another, nor
// on its own after its turn has ended. An empty key is a conversation of its own that the pool does not
// keep, and is closed once its turn ends. A full pool makes room by closing the least recently used idle
// conversation; when every kept conversation runs a turn, there is no room. A conversation whose session
// broke has its program stopped when its turn ends.
type pool[T closer] struct {
	clock     Clock
	mu        sync.Mutex
	kept      map[string]*entry[T]
	isClosed  bool
	closeErrs error
}

func newPool[T closer](clock Clock) *pool[T] {
	return &pool[T]{clock: clock, mu: sync.Mutex{}, kept: map[string]*entry[T]{}, isClosed: false, closeErrs: nil}
}

func (p *pool[T]) keepError(err error) {
	if err == nil {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.closeErrs = errors.Join(p.closeErrs, err)
}

func (p *pool[T]) takeErrors() error {
	p.mu.Lock()
	defer p.mu.Unlock()
	err := p.closeErrs
	p.closeErrs = nil
	return err
}

// lease is an entry a caller holds the turn of: whether the entry was created for the call and whether the pool
// keeps it afterwards.
type lease[T closer] struct {
	entry  *entry[T]
	isNew  bool
	isKept bool
}

func (p *pool[T]) acquire(ctx context.Context, key string, create func() T) (lease[T], error) {
	if key == "" {
		return lease[T]{entry: newEntry(create(), "", p.clock.Now()), isNew: true, isKept: false}, nil
	}
	for {
		p.mu.Lock()
		if p.isClosed {
			p.mu.Unlock()
			return lease[T]{}, errClosed
		}
		found := p.kept[key]
		if found == nil {
			created := newEntry(create(), key, p.clock.Now())
			evicted, hasRoom := p.makeRoom()
			if hasRoom {
				p.kept[key] = created
			}
			p.mu.Unlock()
			p.keepError(closeEntry(ctx, evicted))
			return lease[T]{entry: created, isNew: true, isKept: hasRoom}, nil
		}
		p.mu.Unlock()
		select {
		case found.turn <- struct{}{}:
		case <-ctx.Done():
			return lease[T]{}, ctx.Err()
		}
		p.mu.Lock()
		isGone := found.isGone
		p.mu.Unlock()
		if !isGone {
			return lease[T]{entry: found, isNew: false, isKept: true}, nil
		}
		<-found.turn
	}
}

func (p *pool[T]) makeRoom() (*entry[T], bool) {
	if len(p.kept) < maxSessions {
		return nil, true
	}
	kept := slices.Collect(maps.Values(p.kept))
	slices.SortFunc(kept, func(a, b *entry[T]) int { return a.lastUsed.Compare(b.lastUsed) })
	for _, one := range kept {
		if p.tryTake(one) {
			return one, true
		}
	}
	return nil, false
}

func (p *pool[T]) tryTake(e *entry[T]) bool {
	select {
	case e.turn <- struct{}{}:
	default:
		return false
	}
	delete(p.kept, e.key)
	e.isGone = true
	return true
}

func (p *pool[T]) release(ctx context.Context, e *entry[T], isKept, isBroken bool) {
	p.mu.Lock()
	e.lastUsed = p.clock.Now()
	isClosing := !isKept || isBroken || e.isGone
	if isKept && isClosing && p.kept[e.key] == e {
		delete(p.kept, e.key)
	}
	if isClosing {
		e.isGone = true
	}
	p.mu.Unlock()
	<-e.turn
	if isClosing {
		p.keepError(e.value.close(ctx, isBroken))
	}
}

func (p *pool[T]) closeIdleConversations(ctx context.Context) error {
	now := p.clock.Now()
	var idle []*entry[T]
	p.mu.Lock()
	for _, one := range p.kept {
		if now.Sub(one.lastUsed) >= idleLimit && p.tryTake(one) {
			idle = append(idle, one)
		}
	}
	p.mu.Unlock()
	err := p.takeErrors()
	for _, one := range idle {
		err = errors.Join(err, closeEntry(ctx, one))
	}
	return err
}

func (p *pool[T]) forget(ctx context.Context, prefix string) error {
	p.mu.Lock()
	var forgotten []*entry[T]
	for key, one := range p.kept {
		if strings.HasPrefix(key, prefix) {
			delete(p.kept, key)
			one.isGone = true
			forgotten = append(forgotten, one)
		}
	}
	p.mu.Unlock()
	var err error
	for _, one := range forgotten {
		err = errors.Join(err, one.value.close(ctx, true))
	}
	return err
}

func (p *pool[T]) close(ctx context.Context) error {
	p.mu.Lock()
	p.isClosed = true
	kept := p.kept
	p.kept = map[string]*entry[T]{}
	var idle, running []*entry[T]
	for _, one := range kept {
		one.isGone = true
		select {
		case one.turn <- struct{}{}:
			idle = append(idle, one)
		default:
			running = append(running, one)
		}
	}
	p.mu.Unlock()
	err := p.takeErrors()
	for _, one := range idle {
		err = errors.Join(err, closeEntry(ctx, one))
	}
	for _, one := range running {
		err = errors.Join(err, one.value.close(ctx, true))
	}
	return err
}

func closeEntry[T closer](ctx context.Context, e *entry[T]) error {
	if e == nil {
		return nil
	}
	<-e.turn
	return e.value.close(ctx, false)
}
