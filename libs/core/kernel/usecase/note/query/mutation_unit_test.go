package query

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

type stubLinkBatches struct {
	links        map[string][]domain.ResolvedLink
	backlinks    map[string][]domain.ResolvedLink
	linksErr     error
	backlinksErr error
	linkCalls    int
	backCalls    int
}

func (s *stubLinkBatches) ListLinksOf(_ context.Context, _ domain.VaultID, paths []string) (map[string][]domain.ResolvedLink, error) {
	s.linkCalls++
	if s.linksErr != nil {
		return nil, s.linksErr
	}
	out := map[string][]domain.ResolvedLink{}
	for _, p := range paths {
		if v, ok := s.links[p]; ok {
			out[p] = v
		}
	}
	return out, nil
}

func (s *stubLinkBatches) ListBacklinksOf(_ context.Context, _ domain.VaultID, paths []string) (map[string][]domain.ResolvedLink, error) {
	s.backCalls++
	if s.backlinksErr != nil {
		return nil, s.backlinksErr
	}
	out := map[string][]domain.ResolvedLink{}
	for _, p := range paths {
		if v, ok := s.backlinks[p]; ok {
			out[p] = v
		}
	}
	return out, nil
}

type stubRefQueries struct {
	notes map[string]domain.NoteRef
	err   error
	seen  []string
}

func (s *stubRefQueries) GetNotes(_ context.Context, _ domain.VaultID, paths []string) (map[string]domain.NoteRef, error) {
	s.seen = append([]string(nil), paths...)
	if s.err != nil {
		return nil, s.err
	}
	out := map[string]domain.NoteRef{}
	for _, p := range paths {
		if n, ok := s.notes[p]; ok {
			out[p] = n
		}
	}
	return out, nil
}

func TestRelatedNoteSetRankingAndHelpers(t *testing.T) {
	// getRelation covers all 4 navigable roles and rejects attachments.
	if r, ok := getRelation(domain.RoleParent); !ok || r != domain.RelationParent {
		t.Fatalf("RoleParent = (%q, %v)", r, ok)
	}
	if r, ok := getRelation(domain.RoleChild); !ok || r != domain.RelationChild {
		t.Fatalf("RoleChild = (%q, %v)", r, ok)
	}
	if r, ok := getRelation(domain.RoleJump); !ok || r != domain.RelationJump {
		t.Fatalf("RoleJump = (%q, %v)", r, ok)
	}
	if r, ok := getRelation(domain.RoleRef); !ok || r != domain.RelationReference {
		t.Fatalf("RoleRef = (%q, %v)", r, ok)
	}
	if _, ok := getRelation(domain.RoleAttachment); ok {
		t.Fatalf("RoleAttachment must not be navigable")
	}

	// getOppositeRole flips parent/child and keeps jump/ref.
	if got := getOppositeRole(domain.RoleParent); got != domain.RoleChild {
		t.Fatalf("opposite(parent) = %q", got)
	}
	if got := getOppositeRole(domain.RoleJump); got != domain.RoleJump {
		t.Fatalf("opposite(jump) = %q", got)
	}

	// relatedNoteSet strips direction for non-references, upgrades lower rank, merges reference directions into Both.
	set := &relatedNoteSet{}
	set.add(domain.RelatedNote{NoteRef: domain.NoteRef{Path: "a.md"}, Relation: domain.RelationReference, Direction: domain.DirectionOutgoing})
	set.add(domain.RelatedNote{NoteRef: domain.NoteRef{Path: "a.md"}, Relation: domain.RelationReference, Direction: domain.DirectionIncoming})
	if set.getAll()[0].Direction != domain.DirectionBoth {
		t.Fatalf("reference direction = %q, want Both", set.getAll()[0].Direction)
	}
	set.add(domain.RelatedNote{NoteRef: domain.NoteRef{Path: "a.md"}, Relation: domain.RelationParent, Direction: domain.DirectionOutgoing})
	if set.getAll()[0].Relation != domain.RelationParent || set.getAll()[0].Direction != "" {
		t.Fatalf("upgraded relation = %+v", set.getAll()[0])
	}
	// Lower priority relation does not overwrite Parent.
	set.add(domain.RelatedNote{NoteRef: domain.NoteRef{Path: "a.md"}, Relation: domain.RelationSibling})
	if set.getAll()[0].Relation != domain.RelationParent {
		t.Fatalf("lower rank overwrote parent: %+v", set.getAll()[0])
	}
	set.remove("a.md")
	if len(set.getAll()) != 0 {
		t.Fatalf("remove failed: %+v", set.getAll())
	}

	// uniquePaths and getPaths preserve order and deduplicate.
	if got := uniquePaths([]string{"b.md", "a.md", "b.md"}); !slices.Equal(got, []string{"b.md", "a.md"}) {
		t.Fatalf("uniquePaths = %v", got)
	}
	paths := getPaths("focus.md",
		[]domain.RelatedNote{{NoteRef: domain.NoteRef{Path: "focus.md"}}, {NoteRef: domain.NoteRef{Path: "p.md"}}},
		[]domain.RelatedNote{{NoteRef: domain.NoteRef{Path: "p.md"}}, {NoteRef: domain.NoteRef{Path: "far.md"}}},
	)
	if !slices.Equal(paths, []string{"focus.md", "p.md", "far.md"}) {
		t.Fatalf("getPaths = %v", paths)
	}
}

func TestListRelatedNotesExecuteAndErrors(t *testing.T) {
	ctx := t.Context()
	v := domain.Vault{ID: "v1"}
	boom := errors.New("boom")

	// Empty paths returns empty slice without querying.
	batches := &stubLinkBatches{}
	refs := &stubRefQueries{}
	uc := NewListRelatedNotes(batches, refs)
	graphs, err := uc.Execute(ctx, v, nil, domain.DepthNear)
	if err != nil || len(graphs) != 0 || batches.linkCalls != 0 {
		t.Fatalf("empty Execute = (%v, %v, calls=%d)", graphs, err, batches.linkCalls)
	}

	// Error propagation from ListLinksOf, ListBacklinksOf, and GetNotes.
	batches.linksErr = boom
	if _, err := uc.Execute(ctx, v, []string{"a.md"}, domain.DepthNear); !errors.Is(err, boom) {
		t.Fatalf("expected linksErr, got %v", err)
	}
	batches.linksErr = nil
	batches.backlinksErr = boom
	if _, err := uc.Execute(ctx, v, []string{"a.md"}, domain.DepthNear); !errors.Is(err, boom) {
		t.Fatalf("expected backlinksErr, got %v", err)
	}
	batches.backlinksErr = nil
	refs.err = boom
	if _, err := uc.Execute(ctx, v, []string{"a.md"}, domain.DepthNear); !errors.Is(err, boom) {
		t.Fatalf("expected refs.err, got %v", err)
	}

	// Full DepthFar graph: focus -> parent -> sibling + far neighbor, ignores cross-vault and unknown focus.
	batches = &stubLinkBatches{
		links: map[string][]domain.ResolvedLink{
			"focus.md": {
				{From: "focus.md", To: "parent.md", ToVault: "v1", Link: domain.Link{Role: domain.RoleParent}},
				{From: "focus.md", To: "other.md", ToVault: "v2", Link: domain.Link{Role: domain.RoleJump}},
			},
			"parent.md": {
				{From: "parent.md", To: "focus.md", ToVault: "v1", Link: domain.Link{Role: domain.RoleChild}},
				{From: "parent.md", To: "sibling.md", ToVault: "v1", Link: domain.Link{Role: domain.RoleChild}},
				{From: "parent.md", To: "grand.md", ToVault: "v1", Link: domain.Link{Role: domain.RoleParent}},
			},
		},
		backlinks: map[string][]domain.ResolvedLink{
			"focus.md": {
				{From: "child.md", To: "focus.md", ToVault: "v1", Link: domain.Link{Role: domain.RoleParent}},
			},
		},
	}
	refs = &stubRefQueries{
		notes: map[string]domain.NoteRef{
			"focus.md":   {Path: "focus.md", Title: "Focus"},
			"parent.md":  {Path: "parent.md", Title: "Parent"},
			"child.md":   {Path: "child.md", Title: "Child"},
			"sibling.md": {Path: "sibling.md", Title: "Sibling"},
			"grand.md":   {Path: "grand.md", Title: "Grand"},
		},
	}
	uc = NewListRelatedNotes(batches, refs)
	graphs, err = uc.Execute(ctx, v, []string{"focus.md", "missing.md"}, domain.DepthFar)
	if err != nil || len(graphs) != 2 {
		t.Fatalf("DepthFar Execute = (%+v, %v)", graphs, err)
	}
	if graphs[0].Focus.Path != "focus.md" || len(graphs[0].Connections) == 0 {
		t.Fatalf("focus graph = %+v", graphs[0])
	}
	if graphs[1].Focus.Path != "" || len(graphs[1].Connections) != 0 {
		t.Fatalf("missing focus graph should be empty: %+v", graphs[1])
	}
}

func TestNeighborhoodConnectionsAndHierarchy(t *testing.T) {
	// getUpperName handles RoleChild, RoleParent (both author==key[0] and author==key[1]), and non-hierarchical roles.
	key := pairKey{"a.md", "b.md"}
	if got := getUpperName(key, record{author: "a.md", link: domain.ResolvedLink{Link: domain.Link{Role: domain.RoleChild}}}); got != "a.md" {
		t.Fatalf("child upper = %q", got)
	}
	if got := getUpperName(key, record{author: "a.md", link: domain.ResolvedLink{Link: domain.Link{Role: domain.RoleParent}}}); got != "b.md" {
		t.Fatalf("parent from key[0] upper = %q", got)
	}
	if got := getUpperName(key, record{author: "b.md", link: domain.ResolvedLink{Link: domain.Link{Role: domain.RoleParent}}}); got != "a.md" {
		t.Fatalf("parent from key[1] upper = %q", got)
	}
	if got := getUpperName(key, record{author: "a.md", link: domain.ResolvedLink{Link: domain.Link{Role: domain.RoleJump}}}); got != "" {
		t.Fatalf("jump upper = %q", got)
	}

	// getParent distinguishes earlier parent, later parent, and non-hierarchical jump.
	p, c, h := getParent(key, []record{{author: "a.md", link: domain.ResolvedLink{Link: domain.Link{Role: domain.RoleChild}}}})
	if p != "a.md" || c != "b.md" || !h {
		t.Fatalf("earlier parent = (%q, %q, %v)", p, c, h)
	}
	p, c, h = getParent(key, []record{{author: "a.md", link: domain.ResolvedLink{Link: domain.Link{Role: domain.RoleParent}}}})
	if p != "b.md" || c != "a.md" || !h {
		t.Fatalf("later parent = (%q, %q, %v)", p, c, h)
	}
	p, c, h = getParent(key, []record{{author: "a.md", link: domain.ResolvedLink{Link: domain.Link{Role: domain.RoleJump}}}})
	if p != "b.md" || c != "a.md" || h {
		t.Fatalf("jump = (%q, %q, %v)", p, c, h)
	}

	// createConnection populates AB and BA for both hierarchical and jump pairs.
	conn := createConnection(key, []record{
		{author: "a.md", link: domain.ResolvedLink{Link: domain.Link{Role: domain.RoleChild, Label: "ab"}}},
		{author: "b.md", link: domain.ResolvedLink{Link: domain.Link{Role: domain.RoleParent, Label: "ba"}}},
	})
	if conn.A != "a.md" || conn.B != "b.md" || conn.AB == nil || conn.AB.Label != "ab" || conn.BA == nil || conn.BA.Label != "ba" {
		t.Fatalf("hierarchical connection = %+v", conn)
	}

	jumpConn := createConnection(key, []record{
		{author: "b.md", link: domain.ResolvedLink{Link: domain.Link{Role: domain.RoleJump, Label: "j1"}}},
		{author: "a.md", link: domain.ResolvedLink{Link: domain.Link{Role: domain.RoleJump, Label: "j2"}}},
	})
	if jumpConn.AB == nil || jumpConn.AB.Label != "j1" || jumpConn.BA == nil || jumpConn.BA.Label != "j2" {
		t.Fatalf("jump connection = %+v", jumpConn)
	}

	// pairRecords ignores self-links and undrawn targets, normalizes pair ordering.
	pr := &pairRecords{position: map[string]int{"a.md": 0, "b.md": 1}, byPair: map[pairKey][]record{}}
	pr.add("a.md", domain.ResolvedLink{To: "a.md"})
	pr.add("a.md", domain.ResolvedLink{To: "undrawn.md"})
	pr.add("b.md", domain.ResolvedLink{To: "a.md"})
	if len(pr.pairs) != 1 || pr.pairs[0] != (pairKey{"a.md", "b.md"}) {
		t.Fatalf("pairRecords = %+v", pr.pairs)
	}
}
