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
	"github.com/jiva-studio/numen/libs/core/kernel/domain/window"
	"github.com/jiva-studio/numen/libs/core/kernel/port/machineport"
)

// EntryAdder adds the entries of a file to the history.
type EntryAdder interface {
	// ListUnknown returns the entries whose ULID the history of the vault does not hold.
	ListUnknown(ctx context.Context, vaultID domain.VaultID, entries []historydomain.SharedEntry) ([]historydomain.SharedEntry, error)
	// AddShared adds to the vault the entries of the file its history does not hold.
	AddShared(ctx context.Context, vaultID domain.VaultID, file string, entries []historydomain.SharedEntry) error
}

// ContentKeeper keeps a content under its hash.
type ContentKeeper interface {
	RunLocked(ctx context.Context, run func() error) error
	PutContent(ctx context.Context, content []byte) (string, error)
}

// ReadFiles adds to the history of a vault the entries of its files that this device does not have.
type ReadFiles struct {
	lock     *FilesLock
	files    Files
	format   FileFormat
	states   FileStates
	entries  EntryAdder
	contents ContentKeeper
	clock    machineport.Clock
	limits   Limits
}

// ReadFilesDeps are the parts the read reads and writes.
type ReadFilesDeps struct {
	Lock     *FilesLock
	Files    Files
	Format   FileFormat
	States   FileStates
	Entries  EntryAdder
	Contents ContentKeeper
	Clock    machineport.Clock
	Limits   Limits
}

// NewReadFiles takes its ULIDs from the files: an entry keeps the one it was recorded with.
func NewReadFiles(deps ReadFilesDeps) *ReadFiles {
	return &ReadFiles{
		lock: deps.Lock, files: deps.Files, format: deps.Format, states: deps.States, entries: deps.Entries,
		contents: deps.Contents, clock: deps.Clock, limits: deps.Limits,
	}
}

// Execute reads the files that are new or changed since they were read. A damaged file is skipped and goes to
// report once; a file of a newer version is left. It reads nothing while another process changes the files.
func (u *ReadFiles) Execute(ctx context.Context, v domain.Vault, report window.ErrorHandler) error {
	found, err := listHistoryFiles(ctx, u.files, v)
	if err != nil {
		return err
	}
	states, err := u.states.ListFiles(ctx, v.ID)
	if err != nil || len(found) == 0 && len(states) == 0 {
		return err
	}
	err = u.lock.RunLocked(ctx, v, func() error { return u.read(ctx, v, report) })
	if errors.Is(err, edit.ErrNotExist) || errors.Is(err, vault.ErrClaimed) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("read the history files of %s: %w", v.ID, err)
	}
	return nil
}

func (u *ReadFiles) read(ctx context.Context, v domain.Vault, report window.ErrorHandler) error {
	found, err := listHistoryFiles(ctx, u.files, v)
	if err != nil {
		return err
	}
	states, err := u.states.ListFiles(ctx, v.ID)
	if err != nil {
		return err
	}
	for _, state := range states {
		if !slices.ContainsFunc(found, func(one domain.FileStat) bool { return one.Path == state.Name }) {
			if err := u.states.ForgetFile(ctx, v.ID, state.Name); err != nil {
				return err
			}
		}
	}
	for _, one := range found {
		state, isKnown := findState(states, one.Path)
		if isKnown && state.Size == one.Size && state.ModTime.Equal(one.ModTime) {
			continue
		}
		if err := u.readOne(ctx, v, one, state.IsCurrent, report); err != nil {
			return err
		}
	}
	return nil
}

func (u *ReadFiles) readOne(
	ctx context.Context, v domain.Vault, stat domain.FileStat, isCurrent bool, report window.ErrorHandler,
) error {
	state := historydomain.FileState{Name: stat.Path, Size: stat.Size, ModTime: stat.ModTime, IsCurrent: isCurrent}
	data, err := readFile(ctx, u.files, v, stat.Path)
	if errors.Is(err, edit.ErrNotExist) {
		return nil
	}
	var file historydomain.File
	if err == nil {
		file, err = u.format.DecodeFile(ctx, data, historydomain.MaxSharedContentSize)
	}
	if errors.Is(err, historydomain.ErrNewerFile) {
		// What was known of the file is forgotten, so no limit removes it.
		return u.states.ForgetFile(ctx, v.ID, stat.Path)
	}
	if errors.Is(err, historydomain.ErrDamagedFile) {
		report(fmt.Errorf("skip the history file %s of %s: %w", stat.Path, v.ID, err))
		return u.states.SaveFile(ctx, v.ID, state)
	}
	if err != nil {
		return err
	}
	if err := u.addEntries(ctx, v, stat.Path, file); err != nil {
		return err
	}
	for _, one := range file.Entries {
		if one.Entry.Time.After(state.LastTime) {
			state.LastTime = one.Entry.Time
		}
	}
	return u.states.SaveFile(ctx, v.ID, state)
}

func (u *ReadFiles) addEntries(ctx context.Context, v domain.Vault, name string, file historydomain.File) error {
	var cutoff time.Time
	if age := u.limits.GetLimits().Age; age > 0 {
		cutoff = u.clock.Now().Add(-age)
	}
	recent := slices.DeleteFunc(slices.Clone(file.Entries), func(one historydomain.SharedEntry) bool {
		return one.Entry.Time.Before(cutoff)
	})
	unknown, err := u.entries.ListUnknown(ctx, v.ID, recent)
	if err != nil || len(unknown) == 0 {
		return err
	}
	return u.contents.RunLocked(ctx, func() error {
		return u.keepEntries(ctx, v.ID, name, file, unknown)
	})
}

func (u *ReadFiles) keepEntries(ctx context.Context, vaultID domain.VaultID, name string, file historydomain.File, unknown []historydomain.SharedEntry) error {
	for _, one := range unknown {
		for _, hash := range []string{one.Entry.HashBefore, one.Entry.HashAfter} {
			if content, isHeld := file.Contents[hash]; isHeld {
				if _, err := u.contents.PutContent(ctx, content); err != nil {
					return err
				}
			}
		}
	}
	return u.entries.AddShared(ctx, vaultID, name, unknown)
}
