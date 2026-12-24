// Package recordingqueue schedules one transcription at a time, with user requests ahead of automatic work.
package recordingqueue

import (
	"context"
	"errors"
	"sync"
)

var errClosed = errors.New("the transcriptions are closed")

// Queue tracks each task from its claim through its final report. Only the active task can read a recording.
// Closing a task's channel grants its turn. Each queue serves tasks in arrival order.
type Queue struct {
	closing   chan struct{}
	mu        sync.Mutex
	claims    map[string]chan struct{}
	active    string
	requested []string
	automatic []string
	wg        sync.WaitGroup
}

// New returns an empty queue.
func New() *Queue {
	return &Queue{
		closing: make(chan struct{}), mu: sync.Mutex{}, claims: map[string]chan struct{}{},
		active: "", requested: nil, automatic: nil, wg: sync.WaitGroup{},
	}
}

// Claim reserves a task id until Start finishes or Release returns the claim. A duplicate returns false.
func (r *Queue) Claim(taskID string) (bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.isClosed() {
		// gomutants:disable-next-line RETURN_TRUE reason="the one caller returns the error before it reads whether the run was claimed"
		return false, errClosed
	}
	if _, isHeld := r.claims[taskID]; isHeld {
		return false, nil
	}
	r.claims[taskID] = make(chan struct{})
	r.wg.Add(1)
	return true, nil
}

// Start queues a claimed task and runs it in the background. Close cancels the context of active and waiting tasks.
func (r *Queue) Start(ctx context.Context, taskID string, isUserStarted bool, run func(context.Context)) {
	turn := r.enqueue(taskID, isUserStarted)
	go func() {
		defer r.Release(taskID)
		select {
		case <-turn:
		case <-r.closing:
		}
		runCtx, cancel := r.cancelOnClose(ctx)
		defer cancel()
		run(runCtx)
	}()
}

func (r *Queue) enqueue(taskID string, isUserStarted bool) <-chan struct{} {
	r.mu.Lock()
	defer r.mu.Unlock()
	turn := r.claims[taskID]
	if r.isClosed() {
		return turn
	}
	switch {
	case r.active == "":
		r.active = taskID
		close(turn)
	case isUserStarted:
		r.requested = append(r.requested, taskID)
	default:
		r.automatic = append(r.automatic, taskID)
	}
	return turn
}

// Release returns the claim of a task that could not start.
func (r *Queue) Release(taskID string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.claims, taskID)
	if r.active == taskID {
		r.startNext()
	}
	r.wg.Done()
}

func (r *Queue) startNext() {
	r.active = ""
	for _, queue := range []*[]string{&r.requested, &r.automatic} {
		if len(*queue) == 0 {
			continue
		}
		r.active = (*queue)[0]
		*queue = (*queue)[1:]
		close(r.claims[r.active])
		return
	}
}

// IsRunning reports whether the task has a claim, including while it waits.
func (r *Queue) IsRunning(taskID string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	_, isHeld := r.claims[taskID]
	return isHeld
}

func (r *Queue) cancelOnClose(ctx context.Context) (context.Context, context.CancelFunc) {
	ctx, cancel := context.WithCancel(ctx)
	if r.isClosed() {
		cancel()
		return ctx, cancel
	}
	go func() {
		select {
		case <-r.closing:
			cancel()
		case <-ctx.Done():
		}
	}()
	return ctx, cancel
}

// Close cancels all tasks and waits until each claim is released.
func (r *Queue) Close() {
	r.mu.Lock()
	if !r.isClosed() {
		close(r.closing)
		r.requested, r.automatic = nil, nil
	}
	r.mu.Unlock()
	r.wg.Wait()
}

func (r *Queue) isClosed() bool {
	select {
	case <-r.closing:
		return true
	default:
		return false
	}
}
