package history

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/jiva-studio/numen/libs/shared/note/domain"
	"github.com/jiva-studio/numen/libs/shared/note/edit"

	historydomain "github.com/jiva-studio/numen/libs/core/kernel/domain/history"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/vault"
	"github.com/jiva-studio/numen/libs/core/kernel/port/machineport"
)

// TrimFiles deletes the files of the history of a vault that are past the age it keeps, and then the ones whose last
// entry is the oldest until the rest fits the size limit. The entries of a file go first, then the file.
type TrimFiles struct {
	lock    *FilesLock
	files   Files
	states  FileStates
	entries FileEntries
	clock   machineport.Clock
	limits  Limits
	report  VaultReport
}

// TrimFilesDeps are the parts the trim reads and drops. Report receives a vault that lost files.
type TrimFilesDeps struct {
	Lock    *FilesLock
	Files   Files
	States  FileStates
	Entries FileEntries
	Clock   machineport.Clock
	Limits  Limits
	Report  VaultReport
}

// NewTrimFiles takes the limits read at each trim, so a change of the settings applies at the next one.
func NewTrimFiles(deps TrimFilesDeps) *TrimFiles {
	return &TrimFiles{
		lock: deps.Lock, files: deps.Files, states: deps.States, entries: deps.Entries,
		clock: deps.Clock, limits: deps.Limits, report: deps.Report,
	}
}

// Trim deletes the files past the limits in force. It deletes nothing while another process changes the files.
func (u *TrimFiles) Trim(ctx context.Context, v domain.Vault) error {
	expired, err := u.listExpiredFiles(ctx, v)
	if err != nil || len(expired) == 0 {
		return err
	}
	err = u.lock.RunLocked(ctx, v, func() error { return u.remove(ctx, v) })
	if errors.Is(err, edit.ErrNotExist) || errors.Is(err, vault.ErrClaimed) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("trim the history files of %s: %w", v.ID, err)
	}
	return nil
}

func (u *TrimFiles) listExpiredFiles(ctx context.Context, v domain.Vault) ([]historydomain.FileState, error) {
	found, err := listHistoryFiles(ctx, u.files, v)
	if err != nil || len(found) == 0 {
		return nil, err
	}
	states, err := u.states.ListFiles(ctx, v.ID)
	if err != nil {
		return nil, err
	}
	states = slices.DeleteFunc(states, func(state historydomain.FileState) bool {
		return !slices.ContainsFunc(found, func(one domain.FileStat) bool { return one.Path == state.Name })
	})
	limits := u.limits.GetLimits()
	var cutoff time.Time
	if limits.Age > 0 {
		cutoff = u.clock.Now().Add(-limits.Age)
	}
	return historydomain.SelectExpired(states, cutoff, limits.Size), nil
}

func (u *TrimFiles) remove(ctx context.Context, v domain.Vault) error {
	expired, err := u.listExpiredFiles(ctx, v)
	if err != nil || len(expired) == 0 {
		return err
	}
	for _, one := range expired {
		if err := u.entries.RemoveFileEntries(ctx, v.ID, one.Name); err != nil {
			return err
		}
		if err := u.files.Remove(ctx, v, one.Name); err != nil && !errors.Is(err, edit.ErrNotExist) {
			return err
		}
	}
	u.report(v.ID)
	return nil
}
