// Package scan reads the notes of the vault into the index: all of them, the ones that changed, and
// the ones the plugin wrote.
package scan

import (
	"context"
	"strings"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/todos/backend/ports"
	"github.com/jiva-studio/numen/plugins/todos/backend/todo"
	"github.com/jiva-studio/numen/plugins/todos/backend/usecase/index"
)

// ParseFunc reads the tasks of a note. todo.ParseNote is the one the plugin uses.
type ParseFunc func(raw []byte) ([]todo.Task, error)

// Sources is what the scanner reads the notes and their tags from.
type Sources struct {
	Files ports.FileReader
	Notes ports.NoteLister
	Front ports.Frontmatter
	Parse ParseFunc
}

// Scanner brings the entries of the index up to date with the notes and records each change in the
// revision.
type Scanner struct {
	notes    ports.NoteLister
	store    *index.Index
	revision *index.Revision
	reader   *noteReader
	tags     *tagReader
}

// New returns the scanner that fills the index from the sources.
func New(sources Sources, store *index.Index, revision *index.Revision) *Scanner {
	return &Scanner{
		notes: sources.Notes, store: store, revision: revision,
		reader: &noteReader{files: sources.Files, parse: sources.Parse, store: store},
		tags:   &tagReader{front: sources.Front, store: store},
	}
}

// Scan reads every note and marks the index ready when the last is read.
func (s *Scanner) Scan(ctx context.Context) error {
	paths, err := s.listPaths(ctx)
	if err != nil {
		return err
	}
	if _, err := visit(ctx, paths, s.reader.readNote); err != nil {
		return err
	}
	s.store.Retain(paths)
	if err := s.refreshAllTags(ctx); err != nil {
		return err
	}
	if !s.revision.MarkReady() {
		s.revision.Bump()
	}
	return nil
}

// Refresh checks the notes at the paths, after the renames moved their entries. No path and no
// rename is a full check.
func (s *Scanner) Refresh(ctx context.Context, paths []string, renames []index.Rename) error {
	if len(paths) == 0 && len(renames) == 0 {
		if !s.revision.GetState().IsReady {
			return s.Scan(ctx)
		}
		return s.checkAll(ctx)
	}
	isMoved := s.store.Move(renames)
	checked := make([]string, 0, len(paths))
	for _, path := range paths {
		if !s.store.IsIgnored(path) {
			checked = append(checked, path)
		}
	}
	if err := s.checkPaths(ctx, checked, isMoved); err != nil {
		return err
	}
	return s.refreshTags(ctx, checked)
}

// Apply brings the index up to date with a batch of the file change feed.
func (s *Scanner) Apply(ctx context.Context, batch []host.FileChange) error {
	var paths, tagPaths []string
	isChanged, isMoved := false, false
	for _, change := range batch {
		if s.store.IsIgnored(change.Path) {
			continue
		}
		switch change.Event {
		case host.EventFileRemoved:
			isChanged = s.reader.drop(change.Path) || isChanged
		case host.EventFileMoved:
			isMoved = true
			paths = append(paths, change.Path)
			tagPaths = append(tagPaths, change.Path)
		case host.EventFileAdded, host.EventNoteFrontmatterChanged:
			paths = append(paths, change.Path)
			tagPaths = append(tagPaths, change.Path)
		default:
			paths = append(paths, change.Path)
		}
	}
	if isMoved {
		listed, err := s.listPaths(ctx)
		if err != nil {
			return err
		}
		isChanged = s.store.Retain(listed) || isChanged
	}
	if err := s.checkPaths(ctx, paths, isChanged); err != nil {
		return err
	}
	return s.refreshTags(ctx, tagPaths)
}

// SetIgnoredFolders sets the folders whose notes are not searched.
func (s *Scanner) SetIgnoredFolders(ctx context.Context, folders []string) error {
	var prefixes []string
	for _, folder := range folders {
		folder = strings.TrimSuffix(strings.TrimSpace(folder), "/")
		if folder != "" {
			prefixes = append(prefixes, folder)
		}
	}
	if s.store.SetIgnored(prefixes) {
		s.revision.Bump()
	}
	if !s.revision.GetState().IsReady {
		return nil
	}
	return s.checkAll(ctx)
}

// StoreNote parses the content the plugin wrote to a note and keeps its tasks with the file stat
// after the write, so the next list shows the change without reading the note again.
func (s *Scanner) StoreNote(path string, content []byte, stat domain.FileStat) {
	if s.store.IsIgnored(path) {
		return
	}
	if s.reader.storeNote(path, content, stat) {
		s.revision.Bump()
	}
}

func (s *Scanner) listPaths(ctx context.Context) ([]string, error) {
	listed, err := s.notes.ListPathsOfType(ctx, domain.TypeNote)
	if err != nil {
		return nil, err
	}
	var paths []string
	for _, path := range listed {
		if !s.store.IsIgnored(path) {
			paths = append(paths, path)
		}
	}
	return paths, nil
}

func (s *Scanner) checkAll(ctx context.Context) error {
	paths, err := s.listPaths(ctx)
	if err != nil {
		return err
	}
	isChanged := s.store.Retain(paths)
	if err := s.checkPaths(ctx, paths, isChanged); err != nil {
		return err
	}
	return s.refreshAllTags(ctx)
}

func (s *Scanner) checkPaths(ctx context.Context, paths []string, isChanged bool) error {
	changed, err := visit(ctx, paths, s.reader.checkNote)
	if changed || isChanged {
		s.revision.Bump()
	}
	return err
}

func (s *Scanner) refreshAllTags(ctx context.Context) error {
	changed, err := s.tags.refreshAll(ctx)
	if changed {
		s.revision.Bump()
	}
	return err
}

func (s *Scanner) refreshTags(ctx context.Context, paths []string) error {
	changed, err := s.tags.refresh(ctx, paths)
	if changed {
		s.revision.Bump()
	}
	return err
}
