package history

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/jiva-studio/numen/libs/shared/note/domain"
	"github.com/jiva-studio/numen/libs/shared/note/edit"
	"github.com/jiva-studio/numen/libs/shared/note/ulid"

	historydomain "github.com/jiva-studio/numen/libs/core/kernel/domain/history"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/vault"
	"github.com/jiva-studio/numen/libs/core/kernel/port/machineport"
)

// entryBytes is about what one entry takes in a file, without its contents.
const entryBytes = 300

// Unwritten are the entries of the history that are in no file yet.
type Unwritten interface {
	// ListUnwritten returns the entries recorded no later than until that are in no file, oldest first.
	ListUnwritten(ctx context.Context, vaultID domain.VaultID, until time.Time) ([]historydomain.SharedEntry, error)
	// ClaimEntries puts the entries into the file, each no earlier than notBefore, and returns them as they then are.
	ClaimEntries(ctx context.Context, ids []historydomain.EntryID, file string, notBefore time.Time) ([]historydomain.SharedEntry, error)
	// ConfirmEntries records that the file holds the entries claimed for it.
	ConfirmEntries(ctx context.Context, ids []historydomain.EntryID, file string) error
	// ReleaseEntries takes the entries out of the file they were claimed for.
	ReleaseEntries(ctx context.Context, ids []historydomain.EntryID) error
}

// KeptContents reads the contents of the history this device keeps.
type KeptContents interface {
	ReadContent(ctx context.Context, hash string) ([]byte, error)
	GetContentSize(ctx context.Context, hash string) (int64, error)
}

// WriteFiles copies the entries of a vault that are in no file into the files of its history, adding to the file of
// this device and starting a new one past the size of a file.
type WriteFiles struct {
	lock     *FilesLock
	files    Files
	format   FileFormat
	states   FileStates
	entries  Unwritten
	contents KeptContents
	clock    machineport.Clock
	ids      ulid.Generator
	limits   Limits
	report   VaultReport
}

// WriteFilesDeps are the parts the write reads and writes.
type WriteFilesDeps struct {
	Lock     *FilesLock
	Files    Files
	Format   FileFormat
	States   FileStates
	Entries  Unwritten
	Contents KeptContents
	Clock    machineport.Clock
	Entropy  machineport.Entropy
	Limits   Limits
	Report   VaultReport
}

// NewWriteFiles names each new file and no entry: an entry keeps the ULID it was recorded with.
func NewWriteFiles(deps WriteFilesDeps) *WriteFiles {
	return &WriteFiles{
		lock: deps.Lock, files: deps.Files, format: deps.Format, states: deps.States, entries: deps.Entries,
		contents: deps.Contents, clock: deps.Clock, ids: ulid.NewGenerator(deps.Entropy), limits: deps.Limits,
		report: deps.Report,
	}
}

// Execute writes the entries whose merge window has passed, and every entry when the application is left. An entry
// that is written is never merged with a later save. Entries past the size limit of the history, counted from the
// newest, are written to no file. It writes nothing while another process writes.
func (u *WriteFiles) Execute(ctx context.Context, v domain.Vault, isLeaving bool) error {
	// A wrong clock can put an entry ahead of now, and it is written when the application is left too.
	until := time.Unix(0, math.MaxInt64)
	if !isLeaving {
		until = u.clock.Now().Add(-u.limits.GetLimits().MergeWindow)
	}
	pending, err := u.entries.ListUnwritten(ctx, v.ID, until)
	if err != nil || len(pending) == 0 {
		return err
	}
	err = u.lock.RunLocked(ctx, v, func() error { return u.write(ctx, v, pending) })
	if errors.Is(err, edit.ErrNotExist) || errors.Is(err, vault.ErrClaimed) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("write the history of %s: %w", v.ID, err)
	}
	return nil
}

func (u *WriteFiles) write(ctx context.Context, v domain.Vault, pending []historydomain.SharedEntry) error {
	pending, err := u.skipOverLimit(ctx, pending)
	if err != nil {
		return err
	}
	current, err := u.openCurrent(ctx, v)
	if err != nil {
		return err
	}
	for len(pending) > 0 {
		if current.state.Name == "" {
			if current.state.Name, err = u.createName(); err != nil {
				return err
			}
		}
		count, err := u.countFittingEntries(ctx, pending, len(current.data))
		if err != nil {
			return err
		}
		if current, err = u.appendEntries(ctx, v, current, pending[:count]); err != nil {
			return err
		}
		pending = pending[count:]
		u.report(v.ID)
	}
	return nil
}

// openFile is a file the device adds to: its state, its bytes and the size of its contents unpacked. A new file
// has no name and no bytes.
type openFile struct {
	state   historydomain.FileState
	data    []byte
	decoded int
}

func (u *WriteFiles) openCurrent(ctx context.Context, v domain.Vault) (openFile, error) {
	states, err := u.states.ListFiles(ctx, v.ID)
	if err != nil {
		return openFile{}, err
	}
	at := slices.IndexFunc(states, func(one historydomain.FileState) bool { return one.IsCurrent })
	if at < 0 {
		return openFile{}, nil
	}
	old := openFile{state: historydomain.FileState{LastTime: states[at].LastTime}}
	data, err := readFile(ctx, u.files, v, states[at].Name)
	if errors.Is(err, edit.ErrNotExist) {
		return old, nil
	}
	var file historydomain.File
	if err == nil {
		file, err = u.format.DecodeFile(ctx, data, historydomain.MaxSharedContentSize)
	}
	if errors.Is(err, historydomain.ErrDamagedFile) || errors.Is(err, historydomain.ErrNewerFile) {
		return old, nil
	}
	if err != nil {
		return openFile{}, err
	}
	return openFile{state: states[at], data: data, decoded: countBytes(file.Contents)}, nil
}

func (u *WriteFiles) createName() (string, error) {
	id, err := u.ids.NewID(u.clock.Now())
	if err != nil {
		return "", err
	}
	return historydomain.FilesFolder + "/" + strings.ToLower(id) + ".db", nil
}

func (u *WriteFiles) countFittingEntries(ctx context.Context, pending []historydomain.SharedEntry, size int) (int, error) {
	total := int64(size)
	for i, one := range pending {
		taken, err := u.estimate(ctx, one)
		if err != nil {
			return 0, err
		}
		total += taken
		if total > historydomain.FileSizeLimit {
			return i + 1, nil
		}
	}
	return len(pending), nil
}

func (u *WriteFiles) estimate(ctx context.Context, one historydomain.SharedEntry) (int64, error) {
	total := int64(entryBytes)
	for _, hash := range []string{one.Entry.HashBefore, one.Entry.HashAfter} {
		if hash == "" {
			continue
		}
		size, err := u.contents.GetContentSize(ctx, hash)
		if err != nil {
			return 0, err
		}
		total += size
	}
	return total, nil
}

func (u *WriteFiles) skipOverLimit(ctx context.Context, pending []historydomain.SharedEntry) ([]historydomain.SharedEntry, error) {
	var total int64
	for i, one := range slices.Backward(pending) {
		taken, err := u.estimate(ctx, one)
		if err != nil {
			return nil, err
		}
		if total += taken; total > u.limits.GetLimits().Size {
			if _, err := u.entries.ClaimEntries(ctx, listIDs(pending[:i+1]), historydomain.SkippedFile, time.Time{}); err != nil {
				return nil, err
			}
			return pending[i+1:], nil
		}
	}
	return pending, nil
}

func (u *WriteFiles) appendEntries(
	ctx context.Context, v domain.Vault, current openFile, pending []historydomain.SharedEntry,
) (openFile, error) {
	name := current.state.Name
	claimed, err := u.entries.ClaimEntries(ctx, listIDs(pending), historydomain.PendingPrefix+name, current.state.LastTime)
	if err != nil || len(claimed) == 0 {
		return current, err
	}
	data, decoded, err := u.writeFile(ctx, v, current, claimed)
	if err != nil {
		return current, errors.Join(err, u.entries.ReleaseEntries(ctx, listIDs(claimed)))
	}
	if err := u.entries.ConfirmEntries(ctx, listIDs(claimed), name); err != nil {
		return current, err
	}
	state := historydomain.FileState{
		Name: name, Size: int64(len(data)), LastTime: current.state.LastTime,
		IsCurrent: len(data) <= historydomain.FileSizeLimit && decoded <= historydomain.DecodedSizeLimit,
	}
	for _, one := range claimed {
		if one.Entry.Time.After(state.LastTime) {
			state.LastTime = one.Entry.Time
		}
	}
	if err := u.saveState(ctx, v, state); err != nil {
		return current, err
	}
	if !state.IsCurrent {
		return openFile{state: historydomain.FileState{LastTime: state.LastTime}}, nil
	}
	return openFile{state: state, data: data, decoded: decoded}, nil
}

func (u *WriteFiles) writeFile(
	ctx context.Context, v domain.Vault, current openFile, claimed []historydomain.SharedEntry,
) (data []byte, decoded int, err error) {
	contents, err := u.readContents(ctx, claimed)
	if err != nil {
		return nil, 0, err
	}
	data, err = u.format.AppendToFile(ctx, current.data, historydomain.File{Entries: claimed, Contents: contents})
	if err != nil {
		return nil, 0, err
	}
	return data, current.decoded + countBytes(contents), u.files.Write(ctx, v, current.state.Name, bytes.NewReader(data))
}

func countBytes(contents map[string][]byte) int {
	total := 0
	for _, one := range contents {
		total += len(one)
	}
	return total
}

func (u *WriteFiles) readContents(ctx context.Context, entries []historydomain.SharedEntry) (map[string][]byte, error) {
	contents := map[string][]byte{}
	for _, one := range entries {
		for _, hash := range []string{one.Entry.HashBefore, one.Entry.HashAfter} {
			if _, isRead := contents[hash]; hash == "" || isRead {
				continue
			}
			content, err := u.contents.ReadContent(ctx, hash)
			if errors.Is(err, historydomain.ErrContentNotKept) {
				continue
			}
			if err != nil {
				return nil, err
			}
			contents[hash] = content
		}
	}
	return contents, nil
}

func (u *WriteFiles) saveState(ctx context.Context, v domain.Vault, state historydomain.FileState) error {
	found, err := listHistoryFiles(ctx, u.files, v)
	if err != nil {
		return err
	}
	for _, one := range found {
		if one.Path == state.Name {
			state.Size, state.ModTime = one.Size, one.ModTime
		}
	}
	return u.states.SaveFile(ctx, v.ID, state)
}

func listIDs(entries []historydomain.SharedEntry) []historydomain.EntryID {
	ids := make([]historydomain.EntryID, 0, len(entries))
	for _, one := range entries {
		ids = append(ids, one.Entry.ID)
	}
	return ids
}
