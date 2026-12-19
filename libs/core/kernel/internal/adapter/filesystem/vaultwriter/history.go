package vaultwriter

import (
	"context"
	"errors"
	"io/fs"
	"os"
	pathpkg "path"
	"path/filepath"
	"strings"

	"github.com/jiva-studio/numen/libs/shared/note/domain"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/history"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/vault"
)

// History records the writes made through the writers. It is called under the write lock of the vault, so the
// version before a write is the content the write replaced.
type History interface {
	Record(ctx context.Context, change history.Change) error
}

// recording is where the writes of one vault are recorded. A writer without a history records nothing.
type recording struct {
	history History
	vault   domain.VaultID
	report  func(error)
}

func (r recording) isRecorded(ctx context.Context, paths ...string) bool {
	if r.history == nil {
		return false
	}
	caller := vault.GetCaller(ctx)
	for _, path := range paths {
		if history.IsRecorded(caller, filepath.ToSlash(path)) {
			return true
		}
	}
	return false
}

// record hands the change to the history. A change the history cannot record does not fail the write; it goes to
// report.
func (r recording) record(ctx context.Context, change history.Change) {
	change.Vault = r.vault
	err := r.history.Record(ctx, change)
	if err != nil && r.report != nil {
		r.report(err)
	}
}

// recordWrite records a write of content with the hash to path over the file the write found there.
func (r recording) recordWrite(ctx context.Context, path string, found before, content []byte, hash string) {
	if found.existed && found.version.Hash == hash {
		return
	}
	kind := history.KindWrite
	if !found.existed {
		kind = history.KindCreate
	}
	after := history.Version{Hash: hash}
	if history.IsContentKept(path, int64(len(content))) {
		after.Content, after.HasContent = content, true
	}
	r.record(ctx, history.Change{Kind: kind, Path: filepath.ToSlash(path), Before: found.version, After: after})
}

// recordMove records the move of the file or the folder from to to. A move into the trash is a removal.
func (r recording) recordMove(ctx context.Context, from, to string, moved history.Version) {
	kind := history.KindMove
	if isInTrash(to) && !isInTrash(from) {
		kind = history.KindRemove
	}
	moved.Content, moved.HasContent = nil, false
	r.record(ctx, history.Change{
		Kind: kind, Path: filepath.ToSlash(to), PathBefore: filepath.ToSlash(from), Before: moved, After: moved,
	})
}

// recordRemoval records the deletion of the file at path, which held removed. A file taken off the disk keeps no
// content in the history.
func (r recording) recordRemoval(ctx context.Context, path string, removed history.Version) {
	removed.Content, removed.HasContent = nil, false
	slashed := filepath.ToSlash(path)
	r.record(ctx, history.Change{Kind: history.KindRemove, Path: slashed, PathBefore: slashed, Before: removed})
}

func isInTrash(path string) bool {
	first, _, _ := strings.Cut(pathpkg.Clean(filepath.ToSlash(path)), "/")
	return strings.EqualFold(first, TrashDir)
}

// readVersion reads the file at name as a version: its hash and its content where the history keeps them, and
// whether a file is there. A folder is not a file; a file too large to keep is a version without a hash.
func readVersion(root *os.Root, name, path string) (history.Version, bool, error) {
	info, err := root.Stat(name)
	if errors.Is(err, fs.ErrNotExist) {
		return history.Version{}, false, nil
	}
	if err != nil {
		return history.Version{}, false, err
	}
	if !info.Mode().IsRegular() {
		return history.Version{}, false, nil
	}
	if !history.IsContentKept(path, info.Size()) {
		return history.Version{}, true, nil
	}
	content, err := root.ReadFile(name)
	if err != nil {
		return history.Version{}, true, err
	}
	return history.Version{Hash: domain.HashContent(content), Content: content, HasContent: true}, true, nil
}

// before is the file at a path as a write found it, for the entry the write adds.
type before struct {
	version history.Version
	existed bool
}

// readBefore reads the file at name before a write to path, and returns false where the write is not recorded. A
// file that cannot be read leaves the write unrecorded and goes to report.
func (r recording) readBefore(ctx context.Context, root *os.Root, name string, paths ...string) (before, bool) {
	if !r.isRecorded(ctx, paths...) {
		return before{}, false
	}
	version, existed, err := readVersion(root, name, paths[0])
	if err != nil {
		if r.report != nil {
			r.report(err)
		}
		return before{}, false
	}
	return before{version: version, existed: existed}, true
}

// recordStreamed records a write that streamed its content into the file at name, reading the file back where the
// history keeps its content.
func (r recording) recordStreamed(ctx context.Context, root *os.Root, name, path string, found before) {
	after, _, err := readVersion(root, name, path)
	if err != nil {
		if r.report != nil {
			r.report(err)
		}
		return
	}
	if found.existed && found.version.Hash != "" && found.version.Hash == after.Hash {
		return
	}
	kind := history.KindWrite
	if !found.existed {
		kind = history.KindCreate
	}
	r.record(ctx, history.Change{Kind: kind, Path: filepath.ToSlash(path), Before: found.version, After: after})
}

// renameRecorded runs the rename of a streamed write under the write lock and records the write.
func (r recording) renameRecorded(ctx context.Context, root *os.Root, name, path string, rename func() error) error {
	found, recorded := r.readBefore(ctx, root, name, path)
	if err := rename(); err != nil {
		return err
	}
	if recorded {
		r.recordStreamed(ctx, root, name, path, found)
	}
	return nil
}
