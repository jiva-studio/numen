// Package recordingqueue orders transcriptions by priority and arrival.
package recordingqueue

// Queue tracks task claims and one active turn. Waiting requests of each priority run in arrival order.
type Queue[T any] struct {
	claims    map[string]struct{}
	isActive  bool
	requested []T
	automatic []T
}

// New returns an empty queue.
func New[T any]() *Queue[T] {
	return &Queue[T]{claims: map[string]struct{}{}, isActive: false, requested: nil, automatic: nil}
}

// Claim reserves a task id and returns false for a duplicate.
func (q *Queue[T]) Claim(taskID string) bool {
	if q.IsRunning(taskID) {
		return false
	}
	q.claims[taskID] = struct{}{}
	return true
}

// IsRunning reports whether the task has a claim, including while it waits.
func (q *Queue[T]) IsRunning(taskID string) bool {
	_, isHeld := q.claims[taskID]
	return isHeld
}

// Release removes the claim of a task.
func (q *Queue[T]) Release(taskID string) {
	delete(q.claims, taskID)
}

// Reserve takes the turn if the queue is idle.
func (q *Queue[T]) Reserve() bool {
	if q.isActive {
		return false
	}
	q.isActive = true
	return true
}

// Enqueue takes an idle turn immediately or queues the request behind others of the same priority.
func (q *Queue[T]) Enqueue(turn T, isUserStarted bool) bool {
	if q.Reserve() {
		return true
	}
	if isUserStarted {
		q.requested = append(q.requested, turn)
	} else {
		q.automatic = append(q.automatic, turn)
	}
	return false
}

// Next passes the active turn to the next user request, then to automatic work. An empty queue becomes idle.
func (q *Queue[T]) Next() (T, bool) {
	for _, queue := range []*[]T{&q.requested, &q.automatic} {
		if len(*queue) == 0 {
			continue
		}
		turn := (*queue)[0]
		*queue = (*queue)[1:]
		return turn, true
	}
	q.isActive = false
	var empty T
	return empty, false
}

// ClearWaiting removes requests that have yet to take a turn.
func (q *Queue[T]) ClearWaiting() {
	q.requested, q.automatic = nil, nil
}
