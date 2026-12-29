package datafiles

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/vault"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/vaultdata"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
	"github.com/jiva-studio/numen/libs/shared/note/edit"
)

// Report receives each declared file of a vault that was written or removed. name is relative to the service folder.
type Report func(v domain.VaultID, entry vaultdata.Entry, name string)

// NewStoreReport returns a report of the files plugins write to their own folders. It passes the declared ones to
// wakePlugins, which may be nil. name is relative to the service folder.
func NewStoreReport(paths Paths, wakePlugins func(v domain.VaultID, name string)) func(v domain.VaultID, name string) {
	return func(v domain.VaultID, name string) {
		if _, _, err := paths.find(paths.getPath(name)); err == nil && wakePlugins != nil {
			wakePlugins(v, name)
		}
	}
}

// NewReport returns a report that passes every file to wakePlugins and a file of the core to wakeCore also. Either
// may be nil.
func NewReport(wakePlugins func(v domain.VaultID, name string), wakeCore func(domain.VaultID, string)) Report {
	return func(v domain.VaultID, entry vaultdata.Entry, name string) {
		if wakePlugins != nil {
			wakePlugins(v, name)
		}
		if entry.Owner == "" && wakeCore != nil {
			wakeCore(v, entry.ID)
		}
	}
}

// Write writes and removes declared files, and reports each change. Nothing is indexed, and a removed file does not
// go to the trash. No other change of this Write comes between the check of a file and its change.
type Write struct {
	turn   chan struct{}
	paths  Paths
	files  DataReader
	writer DataWriter
	report Report
	drop   Drop
	arrive Arrival
}

// Arrival receives each file of the application itself that was written, before any plugin is notified of
// it. name is relative to the service folder.
type Arrival func(ctx context.Context, v domain.Vault, entryID, name string)

// Drop drops what the application keeps of a declared file of its own before the file is removed. name is relative
// to the service folder.
type Drop func(ctx context.Context, v domain.VaultID, entryID, name string) error

// WithDrop returns the writes that call drop before a file of the core is removed. drop may be nil.
func (u *Write) WithDrop(drop Drop) *Write {
	return &Write{turn: u.turn, paths: u.paths, files: u.files, writer: u.writer, report: u.report, drop: drop, arrive: u.arrive}
}

// WithArrival returns the writes that call arrive after a file of the application itself was written. arrive may be nil.
func (u *Write) WithArrival(arrive Arrival) *Write {
	return &Write{turn: u.turn, paths: u.paths, files: u.files, writer: u.writer, report: u.report, drop: u.drop, arrive: arrive}
}

// NewWrite returns the writes of the declared files of a vault. report may be nil.
func NewWrite(paths Paths, files DataReader, writer DataWriter, report Report) *Write {
	return &Write{turn: make(chan struct{}, 1), paths: paths, files: files, writer: writer, report: report}
}

// Execute replaces the file that matches the baseline, and returns edit.ErrStale for one that changed.
func (u *Write) Execute(
	ctx context.Context, v domain.Vault, path string, content []byte, baseline domain.FileStat,
) (domain.FileStat, error) {
	name, entry, err := u.open(ctx, v, path)
	if err != nil {
		return domain.FileStat{}, err
	}
	u.turn <- struct{}{}
	defer func() { <-u.turn }()
	if err := checkBaseline(ctx, u.files, v, path, name, baseline); err != nil {
		return domain.FileStat{}, err
	}
	return u.write(ctx, v, path, name, entry, bytes.NewReader(content))
}

// ExecuteCreate writes a file that is not there, and returns vault.ErrAlreadyExists for one that is.
func (u *Write) ExecuteCreate(ctx context.Context, v domain.Vault, path string, content []byte) error {
	name, entry, err := u.open(ctx, v, path)
	if err != nil {
		return err
	}
	u.turn <- struct{}{}
	defer func() { <-u.turn }()
	if err := u.checkFree(ctx, v, path, name); err != nil {
		return err
	}
	_, err = u.write(ctx, v, path, name, entry, bytes.NewReader(content))
	return err
}

// ExecutePlace puts a staged file at the path. It returns plugin.ErrHashMismatch for a content that does not have
// the expected hash, edit.ErrStale for a file that changed since the baseline, and vault.ErrAlreadyExists for a
// path that is not free where the baseline is nil.
func (u *Write) ExecutePlace(
	ctx context.Context, v domain.Vault, path string, staged io.ReadSeeker, expectedHash string, baseline *domain.FileStat,
) (domain.FileStat, error) {
	name, entry, err := u.open(ctx, v, path)
	if err != nil {
		return domain.FileStat{}, err
	}
	hash, err := domain.HashReader(staged)
	if err != nil {
		return domain.FileStat{}, err
	}
	if hash != expectedHash {
		return domain.FileStat{}, plugin.ErrHashMismatch
	}
	if _, err := staged.Seek(0, io.SeekStart); err != nil {
		return domain.FileStat{}, err
	}
	u.turn <- struct{}{}
	defer func() { <-u.turn }()
	if baseline == nil {
		err = u.checkFree(ctx, v, path, name)
	} else {
		err = checkBaseline(ctx, u.files, v, path, name, *baseline)
	}
	if err != nil {
		return domain.FileStat{}, err
	}
	return u.write(ctx, v, path, name, entry, staged)
}

// ExecuteRemove removes the file that matches the baseline, and returns the count of files removed. A nil baseline
// takes any file.
func (u *Write) ExecuteRemove(ctx context.Context, v domain.Vault, path string, baseline *domain.FileStat) (int, error) {
	name, entry, err := u.open(ctx, v, path)
	if err != nil {
		return 0, err
	}
	u.turn <- struct{}{}
	defer func() { <-u.turn }()
	if _, err := u.files.Stat(ctx, v, name); err != nil {
		return 0, err
	}
	if baseline != nil {
		if err := checkBaseline(ctx, u.files, v, path, name, *baseline); err != nil {
			return 0, err
		}
	}
	if entry.Owner == "" && u.drop != nil {
		if err := u.drop(ctx, v.ID, entry.ID, name); err != nil {
			return 0, err
		}
	}
	if err := u.writer.Remove(ctx, v, name); err != nil {
		return 0, err
	}
	u.notify(v.ID, entry, name)
	return 1, nil
}

func (u *Write) open(ctx context.Context, v domain.Vault, path string) (string, vaultdata.Entry, error) {
	if err := vault.CheckWrite(ctx, v); err != nil {
		return "", vaultdata.Entry{}, err
	}
	return u.paths.find(path)
}

func (u *Write) checkFree(ctx context.Context, v domain.Vault, path, name string) error {
	_, err := u.files.Stat(ctx, v, name)
	switch {
	case err == nil:
		return fmt.Errorf("%s: %w", path, vault.ErrAlreadyExists)
	case errors.Is(err, edit.ErrNotExist):
		return nil
	}
	return err
}

func (u *Write) write(
	ctx context.Context, v domain.Vault, path, name string, entry vaultdata.Entry, from io.Reader,
) (domain.FileStat, error) {
	if err := u.writer.Write(ctx, v, name, from); err != nil {
		return domain.FileStat{}, err
	}
	if entry.Owner == "" && u.arrive != nil {
		u.arrive(ctx, v, entry.ID, name)
	}
	u.notify(v.ID, entry, name)
	return stat(ctx, u.files, v, path, name)
}

func (u *Write) notify(v domain.VaultID, entry vaultdata.Entry, name string) {
	if u.report != nil {
		u.report(v, entry, name)
	}
}

// IsInServiceFolder reports whether the path leads into the service folder, where only declared files are written.
func (u *Write) IsInServiceFolder(path string) bool { return u.paths.IsInServiceFolder(path) }
