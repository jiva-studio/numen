package search

import (
	"context"
	"strings"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/source"
	"github.com/jiva-studio/numen/libs/core/kernel/port/noteport"
	"github.com/jiva-studio/numen/libs/core/kernel/port/sourceport"
	"github.com/jiva-studio/numen/libs/core/kernel/port/windowport"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

// NameResults are the names that match what was typed and the kind of tab each note opens in, by path.
type NameResults struct {
	Matches  []domain.NameMatch
	TabKinds map[string]string
}

// FindNames finds the names in a vault that match the words typed, with the kind of tab each note opens in.
type FindNames struct {
	pluginReader func() sourceport.PluginReader
	matches      *GetNameMatches
	tabKinds     windowport.TabKinds
}

// NewFindNames creates the search over the names of the index.
func NewFindNames(matches NameMatches, tabKinds windowport.TabKinds, plugins func() sourceport.PluginReader) *FindNames {
	return &FindNames{pluginReader: plugins, matches: NewGetNameMatches(matches), tabKinds: tabKinds}
}

// The default number of results when a client specifies none, and the maximum
// it may request. A window displays a list for reading; a larger number is a
// corpus query and is clamped to the maximum.
const (
	MostFound      = 20
	maxWindowLimit = 200
)

func clampWindowLimit(limit int) int {
	if limit <= 0 {
		return MostFound
	}
	return min(limit, maxWindowLimit)
}

func (u *FindNames) Execute(ctx context.Context, v domain.Vault, query string, limit int) (NameResults, error) {
	return u.ExecuteScoped(ctx, v, query, limit, Parameters{})
}

type scopedNameMatches interface {
	GetScopedNameMatches(ctx context.Context, id domain.VaultID, query source.LexicalQuery) ([]domain.NameMatch, error)
}

func (u *FindNames) ExecuteScoped(ctx context.Context, v domain.Vault, query string, limit int, scope Parameters) (NameResults, error) {
	var found []domain.NameMatch
	var err error
	if index, ok := u.matches.queries.(scopedNameMatches); ok && len(scope.Kinds) > 0 {
		found, err = index.GetScopedNameMatches(ctx, v.ID, source.LexicalQuery{
			Text: query, Limit: clampWindowLimit(limit), Kinds: scope.Kinds,
			PluginPrefix: scope.PluginPrefix, ExcludePrefix: scope.ExcludePrefix,
		})
	} else {
		found, err = u.matches.Execute(ctx, v, query, clampWindowLimit(limit))
	}
	if err != nil {
		return NameResults{}, err
	}
	paths := make([]string, 0, len(found))
	matches := found[:0]
	reads, cancel := context.WithTimeout(ctx, sourceTimeout)
	defer cancel()
	for _, m := range found {
		if _, ok := source.ParsePluginPath(m.Path); !ok {
			paths = append(paths, m.Path)
		} else if visible, err := u.isPluginNameVisible(ctx, reads, v, m); err != nil {
			return NameResults{}, err
		} else if !visible {
			continue
		}
		matches = append(matches, m)
	}
	kinds, err := u.tabKinds.ListTabKinds(ctx, v, paths)
	if err != nil {
		return NameResults{}, err
	}
	return NameResults{Matches: matches, TabKinds: kinds}, nil
}

func (u *FindNames) isPluginNameVisible(ctx, reads context.Context, v domain.Vault, match domain.NameMatch) (bool, error) {
	if u.pluginReader == nil {
		return false, nil
	}
	reader := u.pluginReader()
	if reader == nil {
		return false, nil
	}
	_, err := reader.ReadPluginSource(reads, v, match.Path, match.FileHash)
	if err != nil && ctx.Err() == nil {
		return false, nil
	}
	return err == nil, err
}

// FindTextOutput are the search results found and, for the notes they were read from, what each note is
// and the kind of tab it opens in, by path. A source that is not a note is absent from the maps.
type FindTextOutput struct {
	Results  []domain.SearchResult
	Snippets []Snippet
	Notes    map[string]domain.NoteRef
	Types    map[string]domain.NoteType
	TabKinds map[string]string
}

// FindText searches the text of a vault in one mode and resolves the notes the search results were read from.
type FindText struct {
	finds    resultFinder
	notes    noteport.NoteRefs
	types    noteport.NoteTypes
	tabKinds windowport.TabKinds
}

// NewFindText creates the search over the text of the vault and the notes of the index.
func NewFindText(finds Search, notes noteport.NoteRefs, types noteport.NoteTypes, tabKinds windowport.TabKinds) *FindText {
	return &FindText{finds: finds, notes: notes, types: types, tabKinds: tabKinds}
}

// Execute searches the way `mode` names while the query is being typed, within the kinds and prefixes
// of `scope`, and returns at most `scope.Limit` search results. One source keeps at most `scope.Each` of them;
// when that is not positive, a file keeps one and a plugin group DefaultSearchedResultsPerSource.
// A blank query returns nothing.
func (u *FindText) Execute(ctx context.Context, v domain.Vault, query string, mode Mode, scope Parameters) (FindTextOutput, error) {
	if strings.TrimSpace(query) == "" {
		return FindTextOutput{}, nil
	}
	parameters := GetTypingParameters(mode, clampWindowLimit(scope.Limit))
	parameters.Kinds = scope.Kinds
	parameters.PluginPrefix, parameters.ExcludePrefix = scope.PluginPrefix, scope.ExcludePrefix
	if scope.Each > 0 {
		parameters.Each = min(scope.Each, parameters.Limit)
	}
	parameters.EachGroup = GetResultsPerSource(scope.Each, parameters.Limit)
	found, err := u.finds.Execute(ctx, v, query, parameters)
	if err != nil {
		return FindTextOutput{}, err
	}
	sources := getResultPaths(found)
	notes, err := u.notes.GetNotes(ctx, v.ID, sources)
	if err != nil {
		return FindTextOutput{}, err
	}
	types, err := u.types.GetTypes(ctx, v.ID, sources)
	if err != nil {
		return FindTextOutput{}, err
	}
	kinds, err := u.tabKinds.ListTabKinds(ctx, v, sources)
	if err != nil {
		return FindTextOutput{}, err
	}
	return FindTextOutput{Results: found, Snippets: cutSnippets(found, query), Notes: notes, Types: types, TabKinds: kinds}, nil
}

func getResultPaths(found []domain.SearchResult) []string {
	observed := make(map[string]bool, len(found))
	out := make([]string, 0, len(found))
	for _, p := range found {
		if p.Kind == domain.KindPlugin || observed[p.Path] {
			continue
		}
		observed[p.Path] = true
		out = append(out, p.Path)
	}
	return out
}

// resultFinder searches the text of a vault.
type resultFinder interface {
	Execute(ctx context.Context, v domain.Vault, query string, p Parameters) ([]domain.SearchResult, error)
}
