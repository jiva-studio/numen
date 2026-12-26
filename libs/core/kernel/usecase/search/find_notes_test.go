package search_test

import (
	"context"
	"errors"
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
