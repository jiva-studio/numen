// Package index holds the tasks of the notes of the vault in memory. It is derived from the notes:
// dropping it and scanning again gives the same tasks.
package index

import (
	"crypto/sha256"
	"maps"
	"slices"
	"strings"
	"sync"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/todos/backend/todo"
)

// Rename is a note that moved.
type Rename struct {
	From, To string
}

// Entry is what the index knows of one note: the file stat and the hash of the bytes it parsed, the
// tasks and the tags. A note that cannot be read or parsed has no tasks and is flagged.
type Entry struct {
	Stat         domain.FileStat
	Hash         [sha256.Size]byte
	Tasks        []todo.Task
	Tags         []string
	IsUnreadable bool
}

// Index is the tasks of the notes, one entry for each note, with the projects, contexts and tags
// they carry counted.
type Index struct {
	mu      sync.Mutex
	notes   notes
	ignored []string
}

// New returns an empty index.
func New() *Index {
	return &Index{mu: sync.Mutex{}, notes: newNotes(), ignored: nil}
}

// Get returns the entry of the note at path, and false for a note the index has not read.
func (i *Index) Get(path string) (Entry, bool) {
	i.mu.Lock()
	defer i.mu.Unlock()
	one, isKnown := i.notes.entries[path]
	return one, isKnown
}

// Put sets the entry of the note at path and returns the entry it replaced.
func (i *Index) Put(path string, next Entry) Entry {
	i.mu.Lock()
	defer i.mu.Unlock()
	known := i.notes.entries[path]
	i.notes.put(path, next)
	return known
}

// Drop removes the entry of the note at path and returns it.
func (i *Index) Drop(path string) (Entry, bool) {
	i.mu.Lock()
	defer i.mu.Unlock()
	known, isKnown := i.notes.entries[path]
	i.notes.remove(path)
	return known, isKnown
}

// Retain removes the entries of the notes that are not at the paths and reports whether it removed any.
func (i *Index) Retain(paths []string) bool {
	known := make(map[string]struct{}, len(paths))
	for _, path := range paths {
		known[path] = struct{}{}
	}
	i.mu.Lock()
	defer i.mu.Unlock()
	isRemoved := false
	for path := range i.notes.entries {
		if _, isKnown := known[path]; !isKnown {
			i.notes.remove(path)
			isRemoved = true
		}
	}
	return isRemoved
}

// Move moves the entries of the renamed notes to their new paths, and drops those moved into an
// ignored folder. It reports whether a known note moved.
func (i *Index) Move(renames []Rename) bool {
	i.mu.Lock()
	defer i.mu.Unlock()
	isMoved := false
	for _, rename := range renames {
		one, found := i.notes.entries[rename.From]
		if !found {
			continue
		}
		isMoved = true
		if isUnder(i.ignored, rename.To) {
			i.notes.remove(rename.From)
			continue
		}
		delete(i.notes.entries, rename.From)
		i.notes.remove(rename.To)
		tasks := slices.Clone(one.Tasks)
		for n := range tasks {
			tasks[n].Path = rename.To
		}
		one.Tasks = tasks
		i.notes.entries[rename.To] = one
	}
	return isMoved
}

// SetIgnored sets the folders whose notes the index does not hold, drops the entries under them and
// reports whether it dropped any.
func (i *Index) SetIgnored(folders []string) bool {
	i.mu.Lock()
	defer i.mu.Unlock()
	i.ignored = folders
	isDropped := false
	for path := range i.notes.entries {
		if isUnder(i.ignored, path) {
			i.notes.remove(path)
			isDropped = true
		}
	}
	return isDropped
}

// IsIgnored reports whether the note at path is in an ignored folder.
func (i *Index) IsIgnored(path string) bool {
	i.mu.Lock()
	defer i.mu.Unlock()
	return isUnder(i.ignored, path)
}

// ReplaceTags sets the tags of the known notes at the paths to the found ones, none for a path not
// found, and reports whether a tag list changed.
func (i *Index) ReplaceTags(paths []string, found map[string][]string) bool {
	i.mu.Lock()
	defer i.mu.Unlock()
	isChanged := false
	for _, path := range paths {
		known, isKnown := i.notes.entries[path]
		if !isKnown || slices.Equal(known.Tags, found[path]) {
			continue
		}
		known.Tags = found[path]
		i.notes.put(path, known)
		isChanged = true
	}
	return isChanged
}

// ListEntries returns a copy of the entries by the paths of their notes.
func (i *Index) ListEntries() map[string]Entry {
	i.mu.Lock()
	defer i.mu.Unlock()
	copied := make(map[string]Entry, len(i.notes.entries))
	maps.Copy(copied, i.notes.entries)
	return copied
}

// Restore sets the entries of a snapshot, all but those in an ignored folder.
func (i *Index) Restore(entries map[string]Entry) {
	i.mu.Lock()
	defer i.mu.Unlock()
	for path, one := range entries {
		if !isUnder(i.ignored, path) {
			i.notes.put(path, one)
		}
	}
}

func isUnder(folders []string, path string) bool {
	return slices.ContainsFunc(folders, func(folder string) bool {
		return path == folder || strings.HasPrefix(path, folder+"/")
	})
}
