package search

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/searchsource"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/source"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

type rankingIndex struct {
	err   error
	words []source.LexicalQuery
}

func (i *rankingIndex) FindLexical(_ context.Context, _ domain.VaultID, q source.LexicalQuery) ([]domain.SearchResult, error) {
	i.words = append(i.words, q)
	return nil, i.err
}

func (i *rankingIndex) GetNamedSections(context.Context, domain.VaultID, source.LexicalQuery) ([]domain.SearchResult, error) {
	return nil, i.err
}

func TestRankingPropagatesIndexErrors(t *testing.T) {
	failure := errors.New("index unavailable")
	index := &rankingIndex{err: failure}
	for _, mode := range []Mode{Lexical, ByName} {
		u := New(index, nil, nil, nil, SourceStatus{})
		if _, err := u.Execute(t.Context(), domain.Vault{}, "a", GetTypingParameters(mode, 1)); !errors.Is(err, failure) {
			t.Errorf("mode %v: %v, want index failure", mode, err)
		}
	}
}

func TestTypingParametersSelectOnlyRequestedParticipants(t *testing.T) {
	for _, tc := range []struct {
		mode                    Mode
		lexical, sources, named int
	}{
		{Hybrid, 5, 1, 1}, {Lexical, 5, 0, 0}, {Sources, 0, 1, 0}, {ByName, 0, 0, 1},
	} {
		p := GetTypingParameters(tc.mode, 1)
		if p.Lexical != tc.lexical || p.Sources != tc.sources || p.Named != tc.named || p.Each != 1 || p.EachGroup != 1 {
			t.Errorf("mode %v: parameters = %+v", tc.mode, p)
		}
	}
	for _, p := range []Parameters{{Lexical: 1}, {Sources: 1}, {Named: 1}} {
		p.Each = 2
		got := p.fill()
		if got.EachGroup != 2 || got.Named != p.Named || got.Lexical != p.Lexical || got.Sources != p.Sources {
			t.Errorf("parameters %+v: got %+v", p, got)
		}
	}
}

func TestTextSearchUsesKindsAndDeduplicatesNotePaths(t *testing.T) {
	index := &rankingIndex{err: errors.New("index error")}
	find := NewFindText(New(index, nil, nil, nil, SourceStatus{}), nil, nil, nil)
	kinds := []domain.SourceKind{domain.KindNote}
	_, err := find.Execute(t.Context(), domain.Vault{}, "a", Lexical, Parameters{Kinds: kinds, Each: 1})
	if !errors.Is(err, index.err) || len(index.words) != 1 || !slices.Equal(index.words[0].Kinds, kinds) {
		t.Errorf("request = %v, %v, want note scope and index error", index.words, err)
	}
	hits := []domain.SearchResult{
		{Path: "a.md"}, {Path: "a.md"}, {Path: "messages", Kind: domain.KindPlugin}, {Path: "b.md"},
	}
	if got := getResultPaths(hits); !slices.Equal(got, []string{"a.md", "b.md"}) {
		t.Errorf("result paths = %v, want [a.md b.md]", got)
	}
}

type rankSourceStub struct {
	description searchsource.Description
	matches     []searchsource.Match
	err         error
}

func (s rankSourceStub) Describe() searchsource.Description { return s.description }
func (s rankSourceStub) IndexTexts(context.Context, searchsource.Place, []searchsource.Text) ([][]float32, error) {
	return nil, s.err
}
func (s rankSourceStub) SearchChunks(context.Context, searchsource.Place, searchsource.Query) ([]searchsource.Match, error) {
	return s.matches, s.err
}
func (s rankSourceStub) GetEnclosingResults(context.Context, domain.VaultID, []domain.ChunkID) ([]domain.SearchResult, error) {
	return nil, s.err
}

func TestPluginRankingRequiresDescriptionAndMatches(t *testing.T) {
	failure := errors.New("unavailable")
	source := rankSourceStub{err: failure}
	rank := func() error {
		_, err := NewSource(source, nil).Rank(t.Context(), domain.Vault{}, Query{})
		return err
	}
	if err := rank(); err != nil {
		t.Errorf("undescribed source: %v, want no error", err)
	}
	source.description = searchsource.Description{Width: 1}
	if err := rank(); !errors.Is(err, failure) {
		t.Errorf("failed source: %v, want failure", err)
	}
	source.err = nil
	if err := rank(); err != nil {
		t.Errorf("no matches: %v, want no error", err)
	}
	source.matches = []searchsource.Match{{ChunkID: "a"}}
	if _, err := NewSource(source, rankSourceStub{err: failure}).Rank(t.Context(), domain.Vault{}, Query{}); !errors.Is(err, failure) {
		t.Errorf("failed lookup: %v, want failure", err)
	}
}

func TestSearchIgnoresSourceErrorsWithoutReporter(t *testing.T) {
	failure := errors.New("unavailable")
	u := New(nil, nil, nil, []Participant{rankFunc(func(context.Context) (ParticipantResults, error) { return ParticipantResults{}, failure })}, SourceStatus{})
	if got, err := u.Execute(t.Context(), domain.Vault{}, "a", Parameters{Sources: 1}); err != nil || len(got) != 0 {
		t.Errorf("ranking = %v, %v, want empty results", got, err)
	}
}
