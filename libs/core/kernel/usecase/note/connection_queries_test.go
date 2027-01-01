package note

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/jiva-studio/numen/libs/shared/note/domain"
	"github.com/jiva-studio/numen/libs/shared/note/edit"

	"github.com/jiva-studio/numen/libs/core/kernel/port/noteport"
)

type connectionQueries struct {
	noteport.LinkQueries
	links       []domain.ResolvedLink
	backlinks   []domain.ResolvedLink
	nameErr     error
	linkErr     error
	backlinkErr error
}

func (q connectionQueries) ListNamedPaths(context.Context, domain.VaultID, string) ([]string, error) {
	return nil, q.nameErr
}

func (q connectionQueries) ListLinks(context.Context, domain.VaultID, string) ([]domain.ResolvedLink, error) {
	return q.links, q.linkErr
}

func (q connectionQueries) ListBacklinks(context.Context, domain.VaultID, string) ([]domain.ResolvedLink, error) {
	return q.backlinks, q.backlinkErr
}

func TestConnectionAddressesDeduplicateAliasesWithinTheVault(t *testing.T) {
	v := domain.Vault{ID: "v1"}
	canonical := domain.Address{Scheme: domain.SchemeName, Value: "Sea"}
	alias := domain.Address{Scheme: domain.SchemeName, Value: "notes/Sea"}
	q := connectionQueries{links: []domain.ResolvedLink{
		{Link: domain.Link{Target: canonical}, To: "notes/Sea.md", ToVault: v.ID},
		{Link: domain.Link{Target: alias}, To: "notes/Sea.md", ToVault: v.ID},
		{Link: domain.Link{Target: alias}, To: "notes/Sea.md", ToVault: v.ID},
		{Link: domain.Link{Target: domain.Address{Value: "other vault"}}, To: "notes/Sea.md", ToVault: "v2"},
		{Link: domain.Link{Target: domain.Address{Value: "other note"}}, To: "other.md", ToVault: v.ID},
	}}
	editor := connectionEditor{links: q}
	got, err := editor.getAddresses(t.Context(), v, "a.md", "notes/Sea.md")
	if err != nil || !slices.Equal(got, []domain.Address{canonical, alias}) {
		t.Errorf("addresses = %v, error = %v", got, err)
	}
}

func TestConnectionParentsIncludeOnlyParentLinksAndChildBacklinks(t *testing.T) {
	v := domain.Vault{ID: "v1"}
	q := connectionQueries{
		links: []domain.ResolvedLink{
			{Link: domain.Link{Role: domain.RoleParent}, To: "parent.md", ToVault: v.ID},
			{Link: domain.Link{Role: domain.RoleParent}, To: "foreign.md", ToVault: "v2"},
			{Link: domain.Link{Role: domain.RoleJump}, To: "jump.md", ToVault: v.ID},
		},
		backlinks: []domain.ResolvedLink{
			{Link: domain.Link{Role: domain.RoleChild}, From: "inverse.md"},
			{Link: domain.Link{Role: domain.RoleParent}, From: "child.md"},
		},
	}
	got, err := (connectionEditor{links: q}).getParents(t.Context(), v, "a.md")
	if err != nil || !slices.Equal(got, []string{"parent.md", "inverse.md"}) {
		t.Errorf("parents = %v, error = %v", got, err)
	}
}

func TestConnectionQueriesPropagateLookupFailures(t *testing.T) {
	failure := errors.New("index unavailable")
	v := domain.Vault{ID: "v1"}
	for _, q := range []connectionQueries{{nameErr: failure}, {linkErr: failure}, {backlinkErr: failure}} {
		editor := connectionEditor{links: q, names: q}
		if q.backlinkErr == nil {
			if got, err := editor.getAddresses(t.Context(), v, "a.md", "b.md"); !errors.Is(err, failure) || got != nil {
				t.Errorf("addresses = %v, error = %v", got, err)
			}
		}
		if q.nameErr == nil {
			if got, err := editor.getParents(t.Context(), v, "a.md"); !errors.Is(err, failure) || got != nil {
				t.Errorf("parents = %v, error = %v", got, err)
			}
		}
	}
}

func TestConnectionIndexUpdateSurvivesCancellationAfterTheWrite(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	failure := errors.New("index unavailable")
	editor := connectionEditor{index: func(ctx context.Context, _ domain.Vault, paths []string) error {
		if ctx.Err() != nil || !slices.Equal(paths, []string{"a.md", "b.md"}) {
			t.Errorf("context = %v, paths = %v", ctx.Err(), paths)
		}
		return failure
	}}
	err := editor.updateIndex(ctx, domain.Vault{ID: "v1"}, []noteChange{{path: "a.md"}, {path: "b.md"}})
	if !errors.Is(err, edit.ErrIndexOutdated) || !errors.Is(err, failure) {
		t.Errorf("error = %v", err)
	}
}
