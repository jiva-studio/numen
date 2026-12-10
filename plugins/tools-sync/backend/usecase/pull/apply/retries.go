package apply

import (
	"sync"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/transfer"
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

// Retries is when each file the host refused is tried again, by the wait of transfer.GetRetryWait. A new
// revision of the file is tried at once. They are kept while the plugin runs. Each refusal asks wake for a pass over the
// vault at the end of its wait, since nothing else may name the vault before then.
type Retries struct {
	mu   sync.Mutex
	held map[retryKey]wait
	wake RetryWaker
}

// RetryWaker asks for a pass over a vault at a time.
type RetryWaker interface {
	PassVaultAt(vault domain.VaultID, at time.Time)
}

// NewRetries returns the waits of no file. A nil wake asks for no pass.
func NewRetries(wake RetryWaker) *Retries {
	return &Retries{mu: sync.Mutex{}, held: map[retryKey]wait{}, wake: wake}
}

// IsWaiting reports whether the revision of the file was refused and its wait has not passed. A file that waits asks
// wake again for a pass at the end of its wait, so a later pass handles the file a pass skipped.
func (r *Retries) IsWaiting(vault domain.VaultID, fileID, rev []byte, now time.Time) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	one, isHeld := r.held[retryKey{vault: vault, file: string(fileID)}]
	isWaiting := isHeld && one.rev == string(rev) && now.Before(one.until)
	if isWaiting && r.wake != nil {
		r.wake.PassVaultAt(vault, one.until)
	}
	return isWaiting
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
	one.until = now.Add(transfer.GetRetryWait(one.failures))
	r.held[at] = one
	if r.wake != nil {
		r.wake.PassVaultAt(vault, one.until)
	}
}

// Forget drops the wait of the file.
func (r *Retries) Forget(vault domain.VaultID, fileID []byte) {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.held, retryKey{vault: vault, file: string(fileID)})
}

// Waits is what the applier asks of the retries of the files the host refused.
type Waits interface {
	IsWaiting(vault domain.VaultID, fileID, rev []byte, now time.Time) bool
	Fail(vault domain.VaultID, fileID, rev []byte, now time.Time)
	Forget(vault domain.VaultID, fileID []byte)
}
