package links_test

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/agents-tools-vault/backend/internal/testsupport"
	"github.com/jiva-studio/numen/plugins/agents-tools-vault/backend/usecase/links"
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

type stubResolver struct {
	resolveFn func(ctx context.Context, name string) string
}

func (s *stubResolver) Resolve(ctx context.Context, name string) string {
	if s.resolveFn != nil {
		return s.resolveFn(ctx, name)
	}
	return name
}

func TestList(t *testing.T) {
	errLinks := errors.New("list links failed")
	errBacklinks := errors.New("list backlinks failed")

	t.Run("rejects empty name", func(t *testing.T) {
		uc := links.New(&stubLinkLookup{}, &stubLinkEditor{}, &stubResolver{})
		if _, err := uc.List(t.Context(), "   "); err == nil {
			t.Fatal("expected error for empty name")
		}
	})

	t.Run("propagates ListLinks error", func(t *testing.T) {
		lookup := &stubLinkLookup{
			listLinksFn: func(_ context.Context, _ string) ([]domain.ResolvedLink, error) {
				return nil, errLinks
			},
		}
		uc := links.New(lookup, &stubLinkEditor{}, &stubResolver{})
		if _, err := uc.List(t.Context(), "notes/a.md"); !errors.Is(err, errLinks) {
			t.Fatalf("got error %v, want %v", err, errLinks)
		}
	})

	t.Run("propagates ListBacklinks error", func(t *testing.T) {
		lookup := &stubLinkLookup{
			listBacklinksFn: func(_ context.Context, _ string) ([]domain.ResolvedLink, error) {
				return nil, errBacklinks
			},
		}
		uc := links.New(lookup, &stubLinkEditor{}, &stubResolver{})
		if _, err := uc.List(t.Context(), "notes/a.md"); !errors.Is(err, errBacklinks) {
			t.Fatalf("got error %v, want %v", err, errBacklinks)
		}
	})

	t.Run("resolves path and returns links and backlinks", func(t *testing.T) {
		resolver := &stubResolver{
			resolveFn: func(_ context.Context, _ string) string { return "notes/alpha.md" },
		}
		lookup := &stubLinkLookup{
			listLinksFn: func(_ context.Context, from string) ([]domain.ResolvedLink, error) {
				if from != "notes/alpha.md" {
					t.Fatalf("ListLinks from = %q, want notes/alpha.md", from)
				}
				return []domain.ResolvedLink{{From: from, To: "notes/beta.md"}}, nil
			},
			listBacklinksFn: func(_ context.Context, to string) ([]domain.ResolvedLink, error) {
				if to != "notes/alpha.md" {
					t.Fatalf("ListBacklinks to = %q, want notes/alpha.md", to)
				}
				return []domain.ResolvedLink{{From: "notes/gamma.md", To: to}}, nil
			},
		}
		uc := links.New(lookup, &stubLinkEditor{}, resolver)
		got, err := uc.List(t.Context(), "alpha")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if got.Path != "notes/alpha.md" || len(got.Links) != 1 || len(got.Backlinks) != 1 {
			t.Fatalf("unexpected LinkList: %+v", got)
		}
	})
}

func TestAdd(t *testing.T) {
	newHash := strings.Repeat("b", 64)
	errHost := errors.New("rpc failed")
	errWrite := errors.New("write failed")

	t.Run("rejects empty slice", func(t *testing.T) {
		uc := links.New(&stubLinkLookup{}, &stubLinkEditor{}, &stubResolver{})
		if _, err := uc.Add(t.Context(), nil); err == nil {
			t.Fatal("expected error for empty links")
		}
	})

	t.Run("returns per-item errors without calling editor when all links are invalid", func(t *testing.T) {
		called := false
		editor := &stubLinkEditor{
			addFn: func(_ context.Context, _ []host.LinkAddition) ([]host.LinkResult, error) {
				called = true
				return nil, nil
			},
		}
		uc := links.New(&stubLinkLookup{}, editor, &stubResolver{})
		results, err := uc.Add(t.Context(), []links.LinkChange{
			{From: "notes/a.md", Address: "notes/b.md", Role: "invalid"},
			{From: "notes/a.md", Address: "notes/b.md", Role: "bogus"},
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if called {
			t.Fatal("AddLinks must not be called when all items are invalid")
		}
		if len(results) != 2 || results[0] == nil || results[1] == nil {
			t.Fatalf("unexpected results: %+v", results)
		}
	})

	t.Run("wraps editor error and rejects mismatched result count", func(t *testing.T) {
		valid := []links.LinkChange{
			{From: "notes/a.md", Address: "notes/b.md", Role: "ref"},
		}
		editorErr := &stubLinkEditor{
			addFn: func(_ context.Context, _ []host.LinkAddition) ([]host.LinkResult, error) {
				return nil, errHost
			},
		}
		uc := links.New(&stubLinkLookup{}, editorErr, &stubResolver{})
		if _, err := uc.Add(t.Context(), valid); !errors.Is(err, errHost) {
			t.Fatalf("got error %v, want wrapped %v", err, errHost)
		}

		editorShort := &stubLinkEditor{
			addFn: func(_ context.Context, _ []host.LinkAddition) ([]host.LinkResult, error) {
				return []host.LinkResult{}, nil
			},
		}
		ucShort := links.New(&stubLinkLookup{}, editorShort, &stubResolver{})
		if _, err := ucShort.Add(t.Context(), valid); err == nil || !strings.Contains(err.Error(), "0 of 1") {
			t.Fatalf("got error %v, want count mismatch error", err)
		}
	})

	t.Run("maps mixed valid, invalid, stale, and failed additions to original positions", func(t *testing.T) {
		editor := &stubLinkEditor{
			addFn: func(_ context.Context, additions []host.LinkAddition) ([]host.LinkResult, error) {
				if len(additions) != 3 {
					t.Fatalf("len(additions) = %d, want 3", len(additions))
				}
				return []host.LinkResult{
					{Stat: domain.FileStat{Path: "notes/a.md", Hash: newHash}},
					{Err: host.ErrStale},
					{Err: errWrite},
				}, nil
			},
		}
		uc := links.New(&stubLinkLookup{}, editor, &stubResolver{})
		results, err := uc.Add(t.Context(), []links.LinkChange{
			{From: "notes/bad.md", Address: "notes/b.md", Role: "bogus"},
			{From: "notes/a.md", Address: "notes/b.md", Role: "ref"},
			{From: "notes/stale.md", Address: "notes/b.md", Role: "child"},
			{From: "notes/err.md", Address: "notes/b.md", Role: "parent"},
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(results) != 4 {
			t.Fatalf("len(results) = %d, want 4", len(results))
		}
		if results[0] == nil {
			t.Error("results[0] = nil, want validation error")
		}
		if results[1] != nil {
			t.Errorf("results[1] = %v, want nil", results[1])
		}
		if !errors.Is(results[2], host.ErrStale) || !strings.Contains(results[2].Error(), "notes/stale.md changed while the links were written") {
			t.Errorf("results[2] = %v, want wrapped host.ErrStale", results[2])
		}
		if !errors.Is(results[3], errWrite) {
			t.Errorf("results[3] = %v, want %v", results[3], errWrite)
		}
	})
}

func TestUpdateAndRemove(t *testing.T) {
	newHash := strings.Repeat("c", 64)

	t.Run("Update validates address, role, and from, sends no baseline, and handles stale and success", func(t *testing.T) {
		uc := links.New(&stubLinkLookup{}, &stubLinkEditor{}, &stubResolver{})
		if _, err := uc.Update(t.Context(), links.LinkChange{From: "notes/a.md", Address: ""}); err == nil {
			t.Fatal("expected error for empty address")
		}
		if _, err := uc.Update(t.Context(), links.LinkChange{From: "notes/a.md", Address: "notes/b.md", Role: "bogus"}); err == nil {
			t.Fatal("expected error for invalid role")
		}
		if _, err := uc.Update(t.Context(), links.LinkChange{From: "   ", Address: "notes/b.md", Role: "ref"}); err == nil {
			t.Fatal("expected error for empty from")
		}

		staleEditor := &stubLinkEditor{
			updateFn: func(_ context.Context, _ string, _ domain.Address, _ domain.Link, _ domain.FileStat) (domain.FileStat, error) {
				return domain.FileStat{}, host.ErrStale
			},
		}
		ucStale := links.New(&stubLinkLookup{}, staleEditor, &stubResolver{})
		if _, err := ucStale.Update(t.Context(), links.LinkChange{From: "notes/a.md", Address: "notes/b.md", Role: "ref"}); !errors.Is(err, host.ErrStale) {
			t.Fatalf("got error %v, want wrapped host.ErrStale", err)
		}

		okEditor := &stubLinkEditor{
			updateFn: func(_ context.Context, from string, _ domain.Address, _ domain.Link, baseline domain.FileStat) (domain.FileStat, error) {
				if !baseline.IsZero() {
					t.Fatalf("unexpected baseline: %+v", baseline)
				}
				return domain.FileStat{Path: from, Hash: newHash}, nil
			},
		}
		ucOK := links.New(&stubLinkLookup{}, okEditor, &stubResolver{})
		path, err := ucOK.Update(t.Context(), links.LinkChange{From: "notes/a.md", Address: "notes/b.md", Role: "ref", Label: "see"})
		if err != nil || path != "notes/a.md" {
			t.Fatalf("Update = (%q, %v), want notes/a.md", path, err)
		}
	})

	t.Run("Remove validates address, role, and from, sends no baseline, and handles error and success", func(t *testing.T) {
		uc := links.New(&stubLinkLookup{}, &stubLinkEditor{}, &stubResolver{})
		if _, err := uc.Remove(t.Context(), links.LinkChange{From: "notes/a.md", Address: ""}); err == nil {
			t.Fatal("expected error for empty address")
		}
		if _, err := uc.Remove(t.Context(), links.LinkChange{From: "notes/a.md", Address: "notes/b.md", Role: "bogus"}); err == nil {
			t.Fatal("expected error for invalid role")
		}
		if _, err := uc.Remove(t.Context(), links.LinkChange{From: "", Address: "notes/b.md"}); err == nil {
			t.Fatal("expected error for empty from")
		}

		errRemove := errors.New("remove failed")
		failEditor := &stubLinkEditor{
			removeFn: func(_ context.Context, _ string, _ domain.Address, _ domain.LinkRole, _ domain.FileStat) (domain.FileStat, error) {
				return domain.FileStat{}, errRemove
			},
		}
		ucFail := links.New(&stubLinkLookup{}, failEditor, &stubResolver{})
		if _, err := ucFail.Remove(t.Context(), links.LinkChange{From: "notes/a.md", Address: "notes/b.md"}); !errors.Is(err, errRemove) {
			t.Fatalf("got error %v, want %v", err, errRemove)
		}

		okEditor := &stubLinkEditor{
			removeFn: func(_ context.Context, from string, _ domain.Address, role domain.LinkRole, baseline domain.FileStat) (domain.FileStat, error) {
				if role != domain.RoleRef || !baseline.IsZero() {
					t.Fatalf("role = %q against %+v, want ref against no baseline", role, baseline)
				}
				return domain.FileStat{Path: from, Hash: newHash}, nil
			},
		}
		ucOK := links.New(&stubLinkLookup{}, okEditor, &stubResolver{})
		path, err := ucOK.Remove(t.Context(), links.LinkChange{From: "notes/a.md", Address: "notes/b.md", Role: "ref"})
		if err != nil || path != "notes/a.md" {
			t.Fatalf("Remove = (%q, %v), want notes/a.md", path, err)
		}
	})
}

func TestEveryFieldOfALinkReachesTheHost(t *testing.T) {
	in := links.LinkChange{From: "Tides.md", Address: "Moon", Role: "parent", Type: "source", Label: "pulls", Note: "twice a day"}
	arranger := &testsupport.Arranger{LinkResults: []host.LinkResult{{}}}
	uc := links.New(arranger, arranger, &stubResolver{})

	results, err := uc.Add(t.Context(), []links.LinkChange{in})
	if err != nil || results[0] != nil {
		t.Fatalf("Add gave %v and the error %v", results, err)
	}
	if _, err := uc.Update(t.Context(), in); err != nil {
		t.Fatal(err)
	}
	if _, err := uc.Remove(t.Context(), links.LinkChange{From: "Tides.md", Address: "Moon"}); err != nil {
		t.Fatal(err)
	}

	moon := domain.ParseAddress("Moon")
	change := domain.Link{Role: domain.RoleParent, Type: "source", Label: "pulls", Note: "twice a day", Marker: domain.MarkerNone}
	added := change
	added.Target = moon
	want := []testsupport.Call{
		{"AddLinks", []host.LinkAddition{{From: "Tides.md", Link: added}}},
		{"UpdateLinks", "Tides.md", moon, change, domain.FileStat{}},
		{"RemoveLinks", "Tides.md", moon, domain.LinkRole(""), domain.FileStat{}},
	}
	if !reflect.DeepEqual(arranger.Calls, want) {
		t.Errorf("the host got %+v, want %+v", arranger.Calls, want)
	}
}
