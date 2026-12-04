package transfer

import (
	"sync"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
)

const (
	firstRetry = time.Minute
	lastRetry  = 30 * time.Minute
	// lastShift is the first doubling of firstRetry that reaches lastRetry; a longer shift can overflow.
	lastShift = 5
)

type retryKey struct {
	vault domain.VaultID
	file  string
}

type wait struct {
	rev      string
	failures int
	until    time.Time
}

// Retries is when each file the host refused is tried again: a minute after the first refusal, then twice as long
// after each, up to half an hour. A new revision of the file is tried at once. They are kept while the plugin runs.
type Retries struct {
	mu   sync.Mutex
	held map[retryKey]wait
}

// NewRetries returns the waits of no file.
func NewRetries() *Retries { return &Retries{mu: sync.Mutex{}, held: map[retryKey]wait{}} }

// IsWaiting reports whether the revision of the file was refused and its wait has not passed.
func (r *Retries) IsWaiting(vault domain.VaultID, fileID, rev []byte, now time.Time) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	one, isHeld := r.held[retryKey{vault: vault, file: string(fileID)}]
	return isHeld && one.rev == string(rev) && now.Before(one.until)
}

// Fail starts or doubles the wait of the revision of the file.
func (r *Retries) Fail(vault domain.VaultID, fileID, rev []byte, now time.Time) {
	r.mu.Lock()
	defer r.mu.Unlock()
	at := retryKey{vault: vault, file: string(fileID)}
	one := r.held[at]
	if one.rev != string(rev) {
		one = wait{rev: string(rev), failures: 0, until: time.Time{}}
	}
	one.failures++
	one.until = now.Add(min(firstRetry<<min(one.failures-1, lastShift), lastRetry))
	r.held[at] = one
}

// Forget drops the wait of the file.
func (r *Retries) Forget(vault domain.VaultID, fileID []byte) {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.held, retryKey{vault: vault, file: string(fileID)})
}
