package history

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jiva-studio/numen/libs/shared/note/domain"

	historydomain "github.com/jiva-studio/numen/libs/core/kernel/domain/history"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/window"
	"github.com/jiva-studio/numen/libs/core/kernel/port/machineport"
	"github.com/jiva-studio/numen/libs/core/kernel/port/vaultport"
)

// writeInterval is how often the entries are written into the files of the history: at most this often, so a file
// is not sent to the other devices for every save.
const writeInterval = 5 * time.Minute

// leavingBound is how long the write of the entries left may take when the application is left.
const leavingBound = time.Second

// VaultWriter writes the new entries of one vault into its files.
type VaultWriter interface {
	Execute(ctx context.Context, v domain.Vault, isLeaving bool) error
}

// VaultReader reads the files of one vault that came from other devices.
type VaultReader interface {
	Execute(ctx context.Context, v domain.Vault, report window.ErrorHandler) error
}

// VaultTrimmer deletes the files of one vault that are past the limits.
type VaultTrimmer interface {
	Trim(ctx context.Context, v domain.Vault) error
}

// KeepFiles keeps the files of the history of every vault of the list while a window is open: it writes the new
// entries, reads the files that came from other devices and trims the ones past the limits.
type KeepFiles struct {
	vaults vaultport.VaultList
	write  VaultWriter
	read   VaultReader
	trim   VaultTrimmer
	timer  machineport.Timer
	wake   chan struct{}
}

// NewKeepFiles returns the use case over the write, the read, the trim and the timer it waits on.
func NewKeepFiles(
	vaults vaultport.VaultList, write VaultWriter, read VaultReader, trim VaultTrimmer, timer machineport.Timer,
) *KeepFiles {
	return &KeepFiles{vaults: vaults, write: write, read: read, trim: trim, timer: timer, wake: make(chan struct{}, 1)}
}

// Wake runs the next pass at once where entryID is the data the history is declared under: a file of it came from
// another device. It does nothing for other data and does not wait.
func (u *KeepFiles) Wake(_ domain.VaultID, entryID string) {
	if entryID != historydomain.DataID {
		return
	}
	select {
	case u.wake <- struct{}{}:
	default:
	}
}

// Execute writes, reads and trims now and every five minutes after, and reads and trims at each wake, until ctx
// ends. A vault that fails goes to report, and the others go on.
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

func (u *KeepFiles) keepAll(ctx context.Context, isWriteDue bool, report window.ErrorHandler) {
	err := u.visitVaults(func(v domain.Vault) error {
		var written error
		if isWriteDue {
			written = u.write.Execute(ctx, v, false)
		}
		return errors.Join(written, u.read.Execute(ctx, v, report), u.trim.Trim(ctx, v))
	})
	if err != nil && ctx.Err() == nil {
		report(err)
	}
}

// WriteLeaving writes every entry that is in no file, when the application is left. Its time bound is its own: a
// caller whose time the wait for a running pass used up still gets the write.
func (u *KeepFiles) WriteLeaving(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), leavingBound)
	defer cancel()
	return u.visitVaults(func(v domain.Vault) error { return u.write.Execute(ctx, v, true) })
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
