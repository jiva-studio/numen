// Package audiosession keeps the audio sessions of the core in memory: the chunks a window writes until the call that
// names the session ends, and the plugin each session is routed to.
package audiosession

import (
	"context"
	"crypto/rand"
	"fmt"
	"slices"
	"sync"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/audio"
)

// Sessions holds the sessions by id. A session keeps every chunk until it is dropped, so each read gets the sound
// from its start: a call that tries a row again, or the next row, reads the whole recording. Drop drops one session
// and CloseAll every session. The zero value is not usable; New makes one.
type Sessions struct {
	mu       sync.Mutex
	sessions map[string]*session
}

// session is one session. changed is closed and replaced at each write and at the close, which wakes the readers.
type session struct {
	format   audio.Format
	pluginID string
	chunks   [][]byte
	isClosed bool
	changed  chan struct{}
}

// New returns the sessions with none open.
func New() *Sessions {
	return &Sessions{sessions: map[string]*session{}}
}

// Open opens a session whose chunks have the media type and returns its id, which no one can guess.
func (s *Sessions) Open(format audio.Format) string {
	id := rand.Text()
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sessions[id] = &session{format: format, changed: make(chan struct{})}
	return id
}

// Write adds a copy of the chunk after the chunks written before it. A session that is not open is
// audio.ErrNoSession.
func (s *Sessions) Write(id string, chunk []byte) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	open, isHeld := s.sessions[id]
	if !isHeld || open.isClosed {
		return audio.ErrNoSession
	}
	open.chunks = append(open.chunks, slices.Clone(chunk))
	open.wake()
	return nil
}

// Close closes the session: a reader gets the chunks still held, then the end. A session that is not open is
// already closed.
func (s *Sessions) Close(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if open, isHeld := s.sessions[id]; isHeld && !open.isClosed {
		open.isClosed = true
		open.wake()
	}
}

// CloseAll closes every session and drops them: a reader gets the chunks it still holds, then the end.
func (s *Sessions) CloseAll() {
	s.mu.Lock()
	defer s.mu.Unlock()
	for id, open := range s.sessions {
		if !open.isClosed {
			open.isClosed = true
			open.wake()
		}
		delete(s.sessions, id)
	}
}

// Drop closes the session and forgets it: a reader gets the chunks it has not sent yet, then the end.
func (s *Sessions) Drop(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if open, isHeld := s.sessions[id]; isHeld {
		if !open.isClosed {
			open.isClosed = true
			open.wake()
		}
		delete(s.sessions, id)
	}
}

// Route routes the session to the plugin, in place of the plugin it was routed to before, whose reads end with
// audio.ErrNotRouted. A session the core does not hold is audio.ErrNoSession.
func (s *Sessions) Route(id, pluginID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	held, isHeld := s.sessions[id]
	if !isHeld {
		return audio.ErrNoSession
	}
	held.pluginID = pluginID
	held.wake()
	return nil
}

// Read sends the chunks of the session to send from the first one and then as they are written, and returns nil
// once the session is closed and every chunk is sent. The reader is the plugin the session is routed to: a session
// routed to another plugin, or to none, ends the read with audio.ErrNotRouted, also once the read has started. It
// returns audio.ErrNoSession for a session the core does not hold, the error of send, and the error of the context.
func (s *Sessions) Read(ctx context.Context, pluginID, id string, send func(audio.Chunk) error) error {
	s.mu.Lock()
	held, isHeld := s.sessions[id]
	s.mu.Unlock()
	if !isHeld {
		return audio.ErrNoSession
	}
	for sent := 0; ; {
		if err := ctx.Err(); err != nil {
			return err
		}
		next, err := s.take(held, pluginID, sent)
		switch {
		case err != nil:
			return fmt.Errorf("%w: %s asks for it", err, pluginID)
		case next.hasChunk:
			if err := send(audio.Chunk{Data: next.chunk, Format: held.format}); err != nil {
				return err
			}
			sent++
			continue
		case next.isEnd:
			return nil
		}
		select {
		case <-next.changed:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}

// step is what a read does next: send chunk, end, or wait until changed is closed.
type step struct {
	chunk    []byte
	hasChunk bool
	isEnd    bool
	changed  <-chan struct{}
}

func (s *Sessions) take(held *session, pluginID string, sent int) (step, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if held.pluginID == "" || held.pluginID != pluginID {
		return step{}, audio.ErrNotRouted
	}
	if sent < len(held.chunks) {
		return step{chunk: held.chunks[sent], hasChunk: true}, nil
	}
	return step{isEnd: held.isClosed, changed: held.changed}, nil
}

func (o *session) wake() {
	close(o.changed)
	o.changed = make(chan struct{})
}
