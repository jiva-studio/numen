package linkswire_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/agents-tools-vault/backend/api"
	"github.com/jiva-studio/numen/plugins/agents-tools-vault/backend/usecase/links"
	"github.com/jiva-studio/numen/plugins/agents-tools-vault/backend/wire/linkswire"
)

type stubLinkLookup struct {
	listLinksFn     func(ctx context.Context, from string) ([]domain.ResolvedLink, error)
	listBacklinksFn func(ctx context.Context, to string) ([]domain.ResolvedLink, error)
}

func (s *stubLinkLookup) ListLinks(ctx context.Context, from string) ([]domain.ResolvedLink, error) {
	if s.listLinksFn != nil {
		return s.listLinksFn(ctx, from)
	}
	return nil, nil
}

func (s *stubLinkLookup) ListBacklinks(ctx context.Context, to string) ([]domain.ResolvedLink, error) {
	if s.listBacklinksFn != nil {
		return s.listBacklinksFn(ctx, to)
	}
	return nil, nil
}

type stubLinkEditor struct {
	addFn    func(ctx context.Context, additions []host.LinkAddition) ([]host.LinkResult, error)
	updateFn func(ctx context.Context, from string, to domain.Address, change domain.Link, baseline domain.FileStat) (domain.FileStat, error)
	removeFn func(ctx context.Context, from string, to domain.Address, role domain.LinkRole, baseline domain.FileStat) (domain.FileStat, error)
}

func (s *stubLinkEditor) AddLinks(ctx context.Context, additions []host.LinkAddition) ([]host.LinkResult, error) {
	if s.addFn != nil {
		return s.addFn(ctx, additions)
	}
	return nil, nil
}

func (s *stubLinkEditor) UpdateLinks(ctx context.Context, from string, to domain.Address, change domain.Link, baseline domain.FileStat) (domain.FileStat, error) {
	if s.updateFn != nil {
		return s.updateFn(ctx, from, to, change, baseline)
	}
	return domain.FileStat{}, nil
}

func (s *stubLinkEditor) RemoveLinks(ctx context.Context, from string, to domain.Address, role domain.LinkRole, baseline domain.FileStat) (domain.FileStat, error) {
	if s.removeFn != nil {
		return s.removeFn(ctx, from, to, role, baseline)
	}
	return domain.FileStat{}, nil
}

type stubResolver struct{}

func (s *stubResolver) Resolve(_ context.Context, name string) string { return name }

func TestLinkWireHandlers(t *testing.T) {
	token := strings.Repeat("a", 64)
	newHash := strings.Repeat("b", 64)

	uc := links.New(
		&stubLinkLookup{
			listLinksFn: func(_ context.Context, from string) ([]domain.ResolvedLink, error) {
				return []domain.ResolvedLink{
					{From: from, To: "notes/b.md", Link: domain.Link{Target: domain.ParseAddress("notes/b.md"), Role: domain.RoleRef}},
					{From: from, To: "notes/c.md", Link: domain.Link{Target: domain.Address{Scheme: domain.SchemeNote, Value: "c"}, Role: domain.RoleChild}},
				}, nil
			},
			listBacklinksFn: func(_ context.Context, to string) ([]domain.ResolvedLink, error) {
				return []domain.ResolvedLink{
					{From: "notes/x.md", To: to, Link: domain.Link{Target: domain.ParseAddress("notes/a.md"), Role: domain.RoleParent}, IsAmbiguous: true},
				}, nil
			},
		},
		&stubLinkEditor{
			addFn: func(_ context.Context, _ []host.LinkAddition) ([]host.LinkResult, error) {
				return []host.LinkResult{
					{Stat: domain.FileStat{Path: "notes/a.md", Hash: newHash}},
					{Err: errors.New("write err")},
				}, nil
			},
			updateFn: func(_ context.Context, from string, _ domain.Address, _ domain.Link, _ domain.FileStat) (domain.FileStat, error) {
				return domain.FileStat{Path: from, Hash: newHash}, nil
			},
			removeFn: func(_ context.Context, from string, _ domain.Address, _ domain.LinkRole, _ domain.FileStat) (domain.FileStat, error) {
				return domain.FileStat{Path: from, Hash: newHash}, nil
			},
		},
		&stubResolver{},
	)

	if _, err := linkswire.ListLinks(t.Context(), uc, api.LinkListInput{Path: ""}); err == nil {
		t.Fatal("expected error for empty path")
	}
	listOut, err := linkswire.ListLinks(t.Context(), uc, api.LinkListInput{Path: "notes/a.md"})
	if err != nil || len(listOut.Links) != 2 || len(listOut.Backlinks) != 1 || listOut.Links[1].Address == "" {
		t.Fatalf("ListLinks = (%+v, %v)", listOut, err)
	}

	if _, err := linkswire.AddLinks(t.Context(), uc, api.LinkAddInput{}); err == nil {
		t.Fatal("expected error for empty links")
	}
	addOut, err := linkswire.AddLinks(t.Context(), uc, api.LinkAddInput{
		Links: []api.LinkAddition{
			{From: "notes/a.md", Fingerprint: token, Address: "notes/b.md", Role: "ref"},
			{From: "notes/a.md", Fingerprint: token, Address: "notes/c.md", Role: "child"},
		},
	})
	if err != nil || len(addOut.Results) != 2 || addOut.Results[0].Fingerprint != newHash || addOut.Results[1].Error != "write err" {
		t.Fatalf("AddLinks = (%+v, %v)", addOut, err)
	}

	if _, err := linkswire.UpdateLinks(t.Context(), uc, api.LinkUpdateInput{}); err == nil {
		t.Fatal("expected error for invalid update input")
	}
	updOut, err := linkswire.UpdateLinks(t.Context(), uc, api.LinkUpdateInput{
		From: "notes/a.md", Fingerprint: token, Address: "notes/b.md", Role: "ref",
	})
	if err != nil || updOut.Path != "notes/a.md" || updOut.Fingerprint != newHash {
		t.Fatalf("UpdateLinks = (%+v, %v)", updOut, err)
	}

	if _, err := linkswire.RemoveLinks(t.Context(), uc, api.LinkRemoveInput{}); err == nil {
		t.Fatal("expected error for invalid remove input")
	}
	remOut, err := linkswire.RemoveLinks(t.Context(), uc, api.LinkRemoveInput{
		From: "notes/a.md", Fingerprint: token, Address: "notes/b.md", Role: "ref",
	})
	if err != nil || remOut.Path != "notes/a.md" || remOut.Fingerprint != newHash {
		t.Fatalf("RemoveLinks = (%+v, %v)", remOut, err)
	}
}
