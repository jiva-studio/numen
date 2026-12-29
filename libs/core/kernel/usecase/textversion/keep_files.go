package textversion

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jiva-studio/numen/libs/shared/note/domain"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/text"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/window"
	"github.com/jiva-studio/numen/libs/core/kernel/port/machineport"
	"github.com/jiva-studio/numen/libs/core/kernel/port/vaultport"
)

// readInterval is how often the files of the texts are listed when nothing told that one came.
const readInterval = 5 * time.Minute

// SkippedFiles is why each file of a text that cannot be read was skipped.
type SkippedFiles []error

// FilesReader reads the files of the texts of one vault.
type FilesReader interface {
	Execute(ctx context.Context, v domain.Vault) (SkippedFiles, error)
}

// KeepFiles keeps the records of the text versions of every vault of the list up to date with the files of their
// texts while a window is open.
type KeepFiles struct {
	vaults vaultport.VaultList
	read   FilesReader
	timer  machineport.Timer
	wake   chan struct{}
}

// NewKeepFiles returns the use case over the vaults, the read and the timer it waits on.
func NewKeepFiles(vaults vaultport.VaultList, read FilesReader, timer machineport.Timer) *KeepFiles {
	return &KeepFiles{vaults: vaults, read: read, timer: timer, wake: make(chan struct{}, 1)}
}

// Wake reads at once where entryID is the data the texts are declared under: a file of them came from another
// device. It does nothing for other data and does not wait.
func (u *KeepFiles) Wake(_ domain.VaultID, entryID string) {
	if entryID != text.DataID {
		return
	}
	select {
	case u.wake <- struct{}{}:
	default:
	}
}

// Execute reads the files now, every five minutes and at each wake, until ctx ends. A vault that fails goes to report,
// and the others go on.
func (u *KeepFiles) Execute(ctx context.Context, report window.ErrorHandler) {
	for ctx.Err() == nil {
		u.ReadArrived(ctx, report)
		select {
		case <-ctx.Done():
		case <-u.wake:
		case <-u.timer.StartTimer(readInterval):
		}
	}
}

// ReadArrived reads the files that are new or changed, so their texts are known before the files of a vault are
// indexed and before a plugin looks for the files that have none.
func (u *KeepFiles) ReadArrived(ctx context.Context, report window.ErrorHandler) {
	vaults, err := u.vaults.List()
	if err != nil {
		report(fmt.Errorf("list the vaults: %w", err))
		return
	}
	for _, v := range vaults {
		skipped, err := u.read.Execute(ctx, v)
		if ctx.Err() != nil {
			return
		}
		if err := errors.Join(append(skipped, err)...); err != nil {
			report(fmt.Errorf("read the texts of %s: %w", v.Name, err))
		}
	}
}

// WriteLeaving does nothing: a text is in its file as soon as it is made.
func (u *KeepFiles) WriteLeaving(context.Context) error { return nil }
