package vectorrecipe

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/vector"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/window"
	"github.com/jiva-studio/numen/libs/core/kernel/port/machineport"
	"github.com/jiva-studio/numen/libs/core/kernel/port/vaultport"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

// writeInterval is how often the vectors are written into the files: at most this often, so a file is not sent to
// the other devices for every batch of vectors.
const writeInterval = 5 * time.Minute

// leavingBound is how long the write at the end may take.
const leavingBound = time.Second

// VaultReader reads the files of one vault that came from other devices, and returns in skipped the damaged ones.
type VaultReader interface {
	Execute(ctx context.Context, v domain.Vault) (skipped []error, err error)
}

// VaultStep changes the files of one vault.
type VaultStep func(ctx context.Context, v domain.Vault) error

// KeepFiles keeps the files of vectors of every vault of the list while a window is open: it reads the files that
// came from other devices, writes the new vectors and cleans its own files.
type KeepFiles struct {
	vaults vaultport.VaultList
	read   VaultReader
	write  VaultStep
	clean  VaultStep
	timer  machineport.Timer
	wake   chan struct{}
}

// NewKeepFiles returns the use case over the read, the write, the cleaning and the timer it waits on.
func NewKeepFiles(
	vaults vaultport.VaultList, read VaultReader, write, clean VaultStep, timer machineport.Timer,
) *KeepFiles {
	return &KeepFiles{vaults: vaults, read: read, write: write, clean: clean, timer: timer, wake: make(chan struct{}, 1)}
}

// Wake reads at once where entryID is the data the vectors are declared under: a file of them came from another
// device. It does nothing for other data and does not wait.
func (u *KeepFiles) Wake(_ domain.VaultID, entryID string) {
	if entryID != vector.DataID {
		return
	}
	select {
	case u.wake <- struct{}{}:
	default:
	}
}

// Execute reads, writes and cleans now and every five minutes after, and reads at each wake, until ctx ends. A
// vault that fails goes to report, and the others go on.
func (u *KeepFiles) Execute(ctx context.Context, report window.ErrorHandler) {
	next, isWriteDue := u.timer.StartTimer(writeInterval), true
	for ctx.Err() == nil {
		u.keepAll(ctx, isWriteDue, report)
		select {
		case <-ctx.Done():
		case <-u.wake:
			isWriteDue = false
		case <-next:
			next, isWriteDue = u.timer.StartTimer(writeInterval), true
		}
	}
}

// ReadArrived reads the files that are new or changed, so their vectors are in the index before a vector pass starts.
func (u *KeepFiles) ReadArrived(ctx context.Context, report window.ErrorHandler) {
	err := u.visitVaults(func(v domain.Vault) error {
		skipped, err := u.read.Execute(ctx, v)
		for _, one := range skipped {
			report(one)
		}
		return err
	})
	if err != nil && ctx.Err() == nil {
		report(err)
	}
}

func (u *KeepFiles) keepAll(ctx context.Context, isWriteDue bool, report window.ErrorHandler) {
	u.ReadArrived(ctx, report)
	err := u.visitVaults(func(v domain.Vault) error {
		if !isWriteDue {
			return nil
		}
		return errors.Join(u.write(ctx, v), u.clean(ctx, v))
	})
	if err != nil && ctx.Err() == nil {
		report(err)
	}
}

// WriteLeaving writes every vector that is in no file, when the application is left. Its time bound is its own: a
// caller whose time the wait for a running pass used up still gets the write.
func (u *KeepFiles) WriteLeaving(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), leavingBound)
	defer cancel()
	return u.visitVaults(func(v domain.Vault) error { return u.write(ctx, v) })
}

func (u *KeepFiles) visitVaults(run func(domain.Vault) error) error {
	vaults, err := u.vaults.List()
	if err != nil {
		return fmt.Errorf("list the vaults: %w", err)
	}
	var failures []error
	for _, v := range vaults {
		failures = append(failures, run(v))
	}
	return errors.Join(failures...)
}
