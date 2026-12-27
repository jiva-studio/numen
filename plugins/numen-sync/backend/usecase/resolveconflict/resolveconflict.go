// Package resolveconflict settles a file both computers changed: it keeps the local bytes in a copy next to the file and writes the head over the file.
package resolveconflict

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/ports"
	"golang.org/x/text/unicode/norm"
)

// errFileChanged means the local file changed while it was copied; the conflict is settled on a later pass.
var errFileChanged = errors.New("the local file changed while it was copied")

// maxCopyNumber is the last number a copy name is tried with, so a host that refuses every name ends the search.
const maxCopyNumber = 100

var (
	errNoRoom     = errors.New("the folder of the file leaves no room for the name of a copy")
	errNoFreeName = fmt.Errorf("no free name for a copy up to number %d", maxCopyNumber)
)

// Deps are what the use case needs.
type Deps struct {
	Host ports.Host
}

// ResolveConflict keeps the local bytes of a file in a copy next to it and writes the head over the file.
type ResolveConflict struct{ deps Deps }

// NewResolveConflict returns the use case over the dependencies.
func NewResolveConflict(deps Deps) *ResolveConflict { return &ResolveConflict{deps: deps} }

// Execute keeps the local bytes of the file in a copy next to it, then writes the head over the file.
// The host has no call that copies a file, so the bytes are staged in the store folder range by range and placed at
// the path of the copy.
func (r *ResolveConflict) Execute(ctx context.Context, in ports.ConflictInput) (ports.ConflictOutcome, error) {
	none := ports.ConflictOutcome{Applied: nil, Copy: ""}
	copyPath, isMade, err := findCopy(ctx, r.deps.Host.GetFiles(in.Vault), in.Path, in.Day, in.Local.Hash)
	if err != nil {
		return none, err
	}
	if !isMade {
		if err := r.copyFile(ctx, in, copyPath); err != nil {
			return none, err
		}
	}
	if err := in.Head.Replace(ctx, in.Local.Stat); err != nil {
		return none, err
	}
	return ports.ConflictOutcome{Applied: []string{in.Path, copyPath}, Copy: copyPath}, nil
}

func (r *ResolveConflict) copyFile(ctx context.Context, in ports.ConflictInput, copyPath string) error {
	store, transfers := r.deps.Host.Store(in.Vault), r.deps.Host.GetTransfers(in.Vault)
	pathHash := sha256.Sum256([]byte(copyPath))
	name := "conflict-" + hex.EncodeToString(pathHash[:]) + ".part"
	err := stageFile(ctx, store, transfers, in, name)
	if err == nil {
		_, err = transfers.PlaceFile(ctx, name, copyPath, in.Local.Stat.Hash, nil)
	}
	if errors.Is(err, host.ErrHashMismatch) {
		err = errFileChanged
	}
	if err != nil {
		cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
		defer cancel()
		return fmt.Errorf("write the copy: %w", errors.Join(err, store.Delete(cleanup, name)))
	}
	return nil
}

func stageFile(ctx context.Context, store ports.Store, transfers ports.Transfers, in ports.ConflictInput, name string) error {
	if err := store.Write(ctx, name, nil); err != nil {
		return err
	}
	size := in.Local.Stat.Size
	// An empty file is still read once, so a file that is gone or listed without its content fails as a whole read would.
	for start := int64(0); start == 0 || start < size; {
		got, err := transfers.ReadBytes(ctx, in.Path, start, max(1, min(host.MaxReadBytes, size-start)))
		if err != nil {
			return fmt.Errorf("read the local file: %w", err)
		}
		if isChanged(got.Stat, in.Local.Stat) || len(got.Content) == 0 && size > 0 {
			return errFileChanged
		}
		if len(got.Content) == 0 {
			return nil
		}
		if err := store.Append(ctx, name, got.Content); err != nil {
			return err
		}
		start += int64(len(got.Content))
	}
	return nil
}

func isChanged(now, then domain.FileStat) bool {
	return now.Hash != then.Hash || now.Size != then.Size || !now.ModTime.Equal(then.ModTime)
}

func findCopy(ctx context.Context, files ports.Files, filePath string, day time.Time, hash string) (string, bool, error) {
	for number := 1; number <= maxCopyNumber; number++ {
		name, ok := domain.GetConflictCopyPath(filePath, day, number)
		if !ok {
			return "", false, errNoRoom
		}
		if name == norm.NFC.String(filePath) || !note.IsSyncable(name) {
			continue
		}
		stat, err := files.StatFile(ctx, name)
		if errors.Is(err, host.ErrNotExist) {
			return name, false, nil
		}
		if isTaken(err) {
			continue
		}
		if err != nil {
			return "", false, fmt.Errorf("look for the copy: %w", err)
		}
		if stat.Hash == hash {
			return name, true, nil
		}
	}
	return "", false, errNoFreeName
}

func isTaken(err error) bool {
	return errors.Is(err, host.ErrFileAbsent) || errors.Is(err, host.ErrNotANote) || errors.Is(err, host.ErrIsFolder)
}
