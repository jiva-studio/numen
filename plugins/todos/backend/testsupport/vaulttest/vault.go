// Package vaulttest holds the stub of the host the tests of the todos plugin are built with. Like every call to the
// host, a call with a canceled context returns the error of the context.
package vaulttest

import (
	"context"
	"maps"
	"slices"
	"sync"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
)

const tagsKey = "tags"

type note struct {
	id      int64
	content string
	tags    any
	stat    domain.FileStat
}

// Vault is the notes of one vault with the value of their key tags, and the changes made to them since the feed
// began. Err fails every call, Refused the calls that read the note at a path, and WriteErr every write.
type Vault struct {
	Err      error
	Refused  map[string]error
	WriteErr error
	FeedID   string
	mu       sync.Mutex
	notes    map[string]note
	changes  []host.FileChange
}

// New returns the vault with the notes at the paths, none of them with the key tags.
func New(notes map[string]string) *Vault {
	v := &Vault{
		Err: nil, Refused: map[string]error{}, WriteErr: nil, FeedID: "feed-1",
		mu: sync.Mutex{}, notes: map[string]note{}, changes: nil,
	}
	for _, path := range slices.Sorted(maps.Keys(notes)) {
		v.SetNote(path, notes[path])
	}
	return v
}

// SetNote writes the note at the path, as another program does, and adds it when it is new.
func (v *Vault) SetNote(path, content string) {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.write(path, content)
}

func (v *Vault) write(path, content string) domain.FileStat {
	known, isKnown := v.notes[path]
	event := host.EventFileChanged
	if !isKnown {
		event = host.EventFileAdded
	}
	known.content = content
	return v.put(path, known, event)
}

func (v *Vault) put(path string, one note, event string) domain.FileStat {
	seq := int64(len(v.changes) + 1)
	if one.id == 0 {
		one.id = seq
	}
	one.stat.Path, one.stat.Kind, one.stat.Size, one.stat.ModTime = path, domain.KindNote, int64(len(one.content)), time.Unix(seq, 0)
	v.notes[path] = one
	v.record(path, one, event)
	return one.stat
}

func (v *Vault) record(path string, one note, event string) {
	v.changes = append(v.changes, host.FileChange{
		SourceID: one.id, Path: path, Event: event, Seq: int64(len(v.changes) + 1), Hash: "", Size: 0, ModifiedAt: 0,
	})
}

// SetTags gives the note at the path the value of its key tags.
func (v *Vault) SetTags(path string, value any) {
	v.mu.Lock()
	defer v.mu.Unlock()
	one := v.notes[path]
	one.tags = value
	v.put(path, one, host.EventNoteFrontmatterChanged)
}

func (v *Vault) Remove(path string) {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.record(path, v.notes[path], host.EventFileRemoved)
	delete(v.notes, path)
}

func (v *Vault) Move(from, to string) {
	v.mu.Lock()
	defer v.mu.Unlock()
	moved := v.notes[from]
	delete(v.notes, from)
	v.put(to, moved, host.EventFileMoved)
}

func (v *Vault) GetNote(path string) (content string, isFound bool) {
	v.mu.Lock()
	defer v.mu.Unlock()
	one, isFound := v.notes[path]
	return one.content, isFound
}

func (v *Vault) StatFile(ctx context.Context, path string) (domain.FileStat, error) {
	_, stat, err := v.Read(ctx, path)
	return stat, err
}

func (v *Vault) Read(ctx context.Context, path string) ([]byte, domain.FileStat, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if err := v.check(ctx); err != nil {
		return nil, domain.FileStat{}, err
	}
	if err := v.Refused[path]; err != nil {
		return nil, domain.FileStat{}, err
	}
	one, isFound := v.notes[path]
	if !isFound {
		return nil, domain.FileStat{}, host.ErrNotExist
	}
	return []byte(one.content), one.stat, nil
}

func (v *Vault) check(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	return v.Err
}

// Write returns host.ErrStale when the note was written after the baseline.
func (v *Vault) Write(ctx context.Context, path string, content []byte, baseline domain.FileStat) (domain.FileStat, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if err := v.check(ctx); err != nil {
		return domain.FileStat{}, err
	}
	if v.WriteErr != nil {
		return domain.FileStat{}, v.WriteErr
	}
	if !v.notes[path].stat.IsUnchanged(baseline) {
		return domain.FileStat{}, host.ErrStale
	}
	return v.write(path, string(content)), nil
}

// ListPathsOfType returns the paths of the notes, and none for another type.
func (v *Vault) ListPathsOfType(ctx context.Context, noteType domain.NoteType) ([]string, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if err := v.check(ctx); err != nil || noteType != domain.TypeNote {
		return nil, err
	}
	return slices.Sorted(maps.Keys(v.notes)), nil
}

// ReadFrontmatter returns the notes at the paths of the query, or every note, in one page.
func (v *Vault) ReadFrontmatter(ctx context.Context, q host.FrontmatterQuery) (host.FrontmatterPage, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if err := v.check(ctx); err != nil {
		return host.FrontmatterPage{}, err
	}
	var page host.FrontmatterPage
	for _, path := range slices.Sorted(maps.Keys(v.notes)) {
		if len(q.Paths) > 0 && !slices.Contains(q.Paths, path) {
			continue
		}
		one, values := v.notes[path], map[string]any{}
		if one.tags != nil && slices.Contains(q.Keys, tagsKey) {
			values[tagsKey] = one.tags
		}
		page.Notes = append(page.Notes, host.NoteFrontmatter{SourceID: one.id, Path: path, Values: values})
	}
	return page, nil
}

// ListFileChanges returns every change after the cursor in one page, and a reset for a cursor of another feed.
func (v *Vault) ListFileChanges(ctx context.Context, q host.FileChangeQuery) (host.FileChangePage, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if err := v.check(ctx); err != nil {
		return host.FileChangePage{}, err
	}
	page := host.FileChangePage{
		Changes: nil, Next: host.FileChangeCursor{FeedID: v.FeedID, Seq: int64(len(v.changes))}, IsReset: q.Since.FeedID != v.FeedID, HasMore: false,
	}
	if !page.IsReset {
		page.Changes = slices.Clone(v.changes[q.Since.Seq:])
	}
	return page, nil
}
