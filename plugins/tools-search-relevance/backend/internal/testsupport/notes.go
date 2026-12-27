package testsupport

import (
	"context"
	"fmt"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
)

// Notes lists its ordinary notes in order. The other calls of the lookup are not implemented.
type Notes struct {
	host.NoteLookup
	Refs []domain.NoteRef
}

// NewNotes returns the notes note-1.md, note-2.md and so on, titled title 0, title 1 and so on.
func NewNotes(count int) *Notes {
	notes := &Notes{NoteLookup: nil, Refs: nil}
	notes.SetCount(count)
	return notes
}

// SetCount leaves the first count notes of those NewNotes names.
func (n *Notes) SetCount(count int) {
	n.Refs = make([]domain.NoteRef, count)
	for i := range n.Refs {
		n.Refs[i] = domain.NoteRef{Path: fmt.Sprintf("note-%d.md", i+1), Title: fmt.Sprintf("title %d", i)}
	}
}

func (n *Notes) ListPathsOfType(ctx context.Context, noteType domain.NoteType) ([]string, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if noteType != domain.TypeNote {
		return nil, nil
	}
	paths := make([]string, len(n.Refs))
	for i, ref := range n.Refs {
		paths[i] = ref.Path
	}
	return paths, nil
}

func (n *Notes) GetNotes(ctx context.Context, paths []string) (map[string]domain.NoteRef, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	all := make(map[string]domain.NoteRef, len(n.Refs))
	for _, ref := range n.Refs {
		all[ref.Path] = ref
	}
	refs := map[string]domain.NoteRef{}
	for _, path := range paths {
		if ref, isThere := all[path]; isThere {
			refs[path] = ref
		}
	}
	return refs, nil
}
