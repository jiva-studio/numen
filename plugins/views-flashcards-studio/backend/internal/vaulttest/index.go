package vaulttest

import (
	"context"
	"maps"
	"slices"
	"sync"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
)

// index returns the notes and the links the test gives.
type index struct {
	calls *calls
	vault domain.VaultID
	mu    sync.Mutex
	notes Notes
	state host.IndexState
	moves <-chan host.Move
}

func newIndex(on *calls, vault domain.VaultID) *index {
	return &index{
		calls: on, vault: vault, mu: sync.Mutex{}, notes: Notes{},
		state: host.IndexState{Status: host.Indexed, Reason: ""}, moves: nil,
	}
}

func (x *index) read(ctx context.Context, name string) (Notes, error) {
	if err := x.calls.check(ctx, name); err != nil {
		return nil, err
	}
	x.mu.Lock()
	defer x.mu.Unlock()
	return maps.Clone(x.notes), nil
}

func (x *index) setNote(path string, one Note) {
	x.mu.Lock()
	defer x.mu.Unlock()
	x.notes[path] = one
}

func (x *index) deleteNote(path string) {
	x.mu.Lock()
	defer x.mu.Unlock()
	delete(x.notes, path)
}

func (x *index) EnsureIndexed(ctx context.Context) (host.IndexState, error) {
	if err := x.calls.check(ctx, "EnsureIndexed"); err != nil {
		return host.IndexState{}, err
	}
	x.mu.Lock()
	defer x.mu.Unlock()
	return x.state, nil
}

func (x *index) WatchIndexChanges(ctx context.Context) (<-chan host.Move, error) {
	if err := x.calls.checkCall(ctx, "WatchIndexChanges"); err != nil {
		return nil, err
	}
	x.mu.Lock()
	defer x.mu.Unlock()
	return x.moves, nil
}

func (x *index) ListParseProblems(ctx context.Context) ([]domain.VaultProblem, error) {
	notes, err := x.read(ctx, "ListParseProblems")
	if err != nil {
		return nil, err
	}
	var out []domain.VaultProblem
	for _, path := range slices.Sorted(maps.Keys(notes)) {
		for _, detail := range notes[path].Problems {
			out = append(out, domain.VaultProblem{
				Path: path, Kind: domain.CheckParse, Detail: detail, Target: domain.Address{Scheme: "", Value: ""}, Candidates: nil,
			})
		}
	}
	return out, nil
}

func (x *index) GetNotes(ctx context.Context, paths []string) (map[string]domain.NoteRef, error) {
	notes, err := x.read(ctx, "GetNotes")
	if err != nil {
		return nil, err
	}
	out := map[string]domain.NoteRef{}
	for _, path := range paths {
		if one, isFound := notes[path]; isFound {
			out[path] = domain.NoteRef{Path: path, Title: one.Title, ID: ""}
		}
	}
	return out, nil
}

func (x *index) GetTypes(ctx context.Context, paths []string) (map[string]domain.NoteType, error) {
	notes, err := x.read(ctx, "GetTypes")
	if err != nil {
		return nil, err
	}
	out := map[string]domain.NoteType{}
	for _, path := range paths {
		if one, isFound := notes[path]; isFound {
			out[path] = one.Type
		}
	}
	return out, nil
}

// ListNamedPaths returns no path, which means that no two notes share a name.
func (x *index) ListNamedPaths(ctx context.Context, _ string) ([]string, error) {
	return nil, x.calls.check(ctx, "ListNamedPaths")
}

func (x *index) ListPathsOfType(ctx context.Context, noteType domain.NoteType) ([]string, error) {
	notes, err := x.read(ctx, "ListPathsOfType")
	if err != nil {
		return nil, err
	}
	var out []string
	for _, path := range slices.Sorted(maps.Keys(notes)) {
		if notes[path].Type == noteType {
			out = append(out, path)
		}
	}
	return out, nil
}

func (x *index) ListLinks(ctx context.Context, from string) ([]domain.ResolvedLink, error) {
	notes, err := x.read(ctx, "ListLinks")
	if err != nil {
		return nil, err
	}
	return x.getLinks(notes, from), nil
}

func (x *index) getLinks(notes Notes, from string) []domain.ResolvedLink {
	out := slices.Clone(notes[from].Links)
	for i := range out {
		out[i].From = from
		if out[i].To != "" && out[i].ToVault == "" {
			out[i].ToVault = x.vault
		}
	}
	return out
}

func (x *index) ListBacklinks(ctx context.Context, to string) ([]domain.ResolvedLink, error) {
	notes, err := x.read(ctx, "ListBacklinks")
	if err != nil {
		return nil, err
	}
	var out []domain.ResolvedLink
	for _, from := range slices.Sorted(maps.Keys(notes)) {
		for _, one := range x.getLinks(notes, from) {
			if one.To == to {
				out = append(out, one)
			}
		}
	}
	return out, nil
}

func (x *index) ResolveLinks(
	ctx context.Context, from string, targets []string,
) (map[string]domain.ResolvedLink, error) {
	notes, err := x.read(ctx, "ResolveLinks")
	if err != nil {
		return nil, err
	}
	out := map[string]domain.ResolvedLink{}
	for path, one := range notes {
		for _, target := range targets {
			if !slices.Contains(one.Names, target) {
				continue
			}
			found := NewLink(target, path)
			found.From, found.ToVault = from, x.vault
			out[target] = found
		}
	}
	return out, nil
}
