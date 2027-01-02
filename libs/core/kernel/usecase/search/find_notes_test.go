package search_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"testing/synctest"
	"time"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/source"
	"github.com/jiva-studio/numen/libs/core/kernel/port/sourceport"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/search"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

type nameIndex []domain.NameMatch

func (n nameIndex) GetNameMatches(_ context.Context, _ domain.VaultID, _ string, limit int) ([]domain.NameMatch, error) {
	return n[:min(limit, len(n))], nil
}

type scopedNameIndex struct {
	nameIndex
	query source.LexicalQuery
	err   error
}

func (n *scopedNameIndex) GetScopedNameMatches(_ context.Context, _ domain.VaultID, query source.LexicalQuery) ([]domain.NameMatch, error) {
	n.query = query
	return n.nameIndex, n.err
}

func TestNameLookupUsesScopeOnlyWithKindsAndIndex(t *testing.T) {
	idx := &scopedNameIndex{nameIndex: nameIndex{{Path: "a.md"}}, err: errors.New("scoped lookup")}
	for _, test := range []struct {
		index search.NameMatches
		scope search.Parameters
	}{
		{idx, search.Parameters{}},
		{nameIndex{{Path: "a.md"}}, search.Parameters{Kinds: []domain.SourceKind{domain.KindNote}}},
	} {
		result, err := search.NewFindNames(test.index, &kindsOf{}, nil).ExecuteScoped(t.Context(), domain.Vault{ID: "v"}, "a", 1, test.scope)
		if err != nil || len(result.Matches) != 1 || result.Matches[0].Path != "a.md" {
			t.Errorf("scope %+v: matches = %v, error = %v, want a.md", test.scope, result.Matches, err)
		}
	}
}

func TestPluginNamesPropagateCallerCancellation(t *testing.T) {
	find := search.NewFindNames(nameIndex{{Path: "/plugin/example/texts/group/item"}}, &kindsOf{}, func() sourceport.PluginReader { return hangingReader{} })
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := find.Execute(ctx, domain.Vault{ID: "v"}, "a", 1); !errors.Is(err, context.Canceled) {
		t.Errorf("plugin name lookup = %v, want cancellation", err)
	}
}

func TestScopedNamesPassFiltersAndClampTheLimit(t *testing.T) {
	index := &scopedNameIndex{}
	find := search.NewFindNames(index, &kindsOf{}, nil)
	scope := search.Parameters{
		Kinds: []domain.SourceKind{domain.KindPlugin}, PluginPrefix: "/plugin/chat/", ExcludePrefix: "archive/",
	}
	for _, tc := range []struct{ limit, want int }{{-1, 20}, {7, 7}, {201, 200}} {
		if _, err := find.ExecuteScoped(t.Context(), domain.Vault{ID: "v"}, "river", tc.limit, scope); err != nil {
			t.Fatal(err)
		}
		q := index.query
		if q.Text != "river" || q.Limit != tc.want || !slices.Equal(q.Kinds, scope.Kinds) ||
			q.PluginPrefix != scope.PluginPrefix || q.ExcludePrefix != scope.ExcludePrefix {
			t.Errorf("limit %d: index query %+v", tc.limit, q)
		}
	}
}

func TestScopedNamesReportIndexFailureBeforeReadingTabKinds(t *testing.T) {
	failure := errors.New("index unavailable")
	kinds := &kindsOf{}
	find := search.NewFindNames(&scopedNameIndex{err: failure}, kinds, nil)
	_, err := find.ExecuteScoped(t.Context(), domain.Vault{ID: "v"}, "river", 5, search.Parameters{Kinds: []domain.SourceKind{domain.KindNote}})
	if !errors.Is(err, failure) || len(kinds.requests) != 0 {
		t.Fatalf("error: %v, tab requests: %v", err, kinds.requests)
	}
}

func TestNamesSkipPluginsWithoutAReader(t *testing.T) {
	for _, plugins := range []func() sourceport.PluginReader{nil, func() sourceport.PluginReader { return nil }} {
		kinds := &kindsOf{}
		find := search.NewFindNames(nameIndex{
			{Path: "/plugin/example/texts/group/item"}, {Path: "River.md"},
		}, kinds, plugins)
		got, err := find.Execute(t.Context(), domain.Vault{ID: "v"}, "river", 5)
		if err != nil || len(got.Matches) != 1 || got.Matches[0].Path != "River.md" {
			t.Fatalf("matches: %+v, error: %v", got.Matches, err)
		}
		if len(kinds.requests) != 1 || !slices.Equal(kinds.requests[0], []string{"River.md"}) {
			t.Fatalf("tab requests: %v", kinds.requests)
		}
	}
}

type kindsOf struct {
	kinds    map[string]string
	err      error
	requests [][]string
}

func (k *kindsOf) ListTabKinds(_ context.Context, _ domain.Vault, paths []string) (map[string]string, error) {
	k.requests = append(k.requests, paths)
	return k.kinds, k.err
}

func TestNamesComeWithTheKindOfTabOfTheirNotes(t *testing.T) {
	kinds := &kindsOf{kinds: map[string]string{"Heat.md": "reader"}}
	find := search.NewFindNames(nameIndex{{Path: "Heat.md", Title: "Heat"}, {Path: "Entropy.md", Title: "Entropy"}}, kinds, nil)

	got, err := find.Execute(t.Context(), domain.Vault{ID: "v"}, "e", 5)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Matches) != 2 || got.TabKinds["Heat.md"] != "reader" {
		t.Errorf("found %+v", got)
	}
	if len(kinds.requests) != 1 || len(kinds.requests[0]) != 2 {
		t.Errorf("the tab kinds were requests for %v, want one call naming both notes", kinds.requests)
	}
}

func TestNamesAreLimited(t *testing.T) {
	find := search.NewFindNames(nameIndex{{Path: "a.md"}, {Path: "b.md"}, {Path: "c.md"}}, &kindsOf{}, nil)
	got, err := find.Execute(t.Context(), domain.Vault{ID: "v"}, "x", 2)
	if err != nil || len(got.Matches) != 2 {
		t.Errorf("found %d, %v, want 2", len(got.Matches), err)
	}
}

func TestNamesFailWhenTheKindsOfTabCannotBeChosen(t *testing.T) {
	broken := errors.New("plugin host gone")
	find := search.NewFindNames(nameIndex{{Path: "a.md"}}, &kindsOf{err: broken}, nil)
	if _, err := find.Execute(t.Context(), domain.Vault{ID: "v"}, "a", 5); !errors.Is(err, broken) {
		t.Errorf("answered %v", err)
	}
}

func TestABlankTextQueryFindsNothingAndSearchesNothing(t *testing.T) {
	find := search.NewFindText(search.Search{}, nil, nil, &kindsOf{})
	for _, query := range []string{"", "  \t\n"} {
		got, err := find.Execute(t.Context(), domain.Vault{ID: "v"}, query, search.Hybrid, search.Parameters{Limit: 5})
		if err != nil || len(got.Results) != 0 {
			t.Errorf("query %q found %+v, %v, want nothing", query, got, err)
		}
	}
}

type unreachableReader struct{}

func (unreachableReader) ReadPluginSource(context.Context, domain.Vault, string, string) (source.PluginText, error) {
	return source.PluginText{}, errors.New("connection refused")
}

func TestNamesLeaveOutAPluginNameWhenItsOwnerCannotAnswer(t *testing.T) {
	find := search.NewFindNames(nameIndex{
		{Path: "/plugin/example/texts/group/group", Title: "Wolves", FileHash: "current"},
		{Path: "Wolves.md", Title: "Wolves"},
	}, &kindsOf{}, func() sourceport.PluginReader { return unreachableReader{} })
	got, err := find.Execute(t.Context(), domain.Vault{ID: "v"}, "wolves", 5)
	if err != nil || len(got.Matches) != 1 || got.Matches[0].Path != "Wolves.md" {
		t.Errorf("found %+v, %v", got.Matches, err)
	}
}

type hangingReader struct{}

func (hangingReader) ReadPluginSource(ctx context.Context, _ domain.Vault, _, _ string) (source.PluginText, error) {
	<-ctx.Done()
	return source.PluginText{}, ctx.Err()
}

func TestNamesDoNotWaitForAHangingOwnerPastOneTimeout(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		find := search.NewFindNames(nameIndex{
			{Path: "/plugin/example/texts/one/one", Title: "Wolves", FileHash: "current"},
			{Path: "/plugin/example/texts/two/two", Title: "Wolves", FileHash: "current"},
			{Path: "Wolves.md", Title: "Wolves"},
		}, &kindsOf{}, func() sourceport.PluginReader { return hangingReader{} })
		ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
		defer cancel()
		got, err := find.Execute(ctx, domain.Vault{ID: "v"}, "wolves", 5)
		if err != nil || len(got.Matches) != 1 || ctx.Err() != nil {
			t.Errorf("found %+v, %v, %v", got.Matches, err, ctx.Err())
		}
	})
}
