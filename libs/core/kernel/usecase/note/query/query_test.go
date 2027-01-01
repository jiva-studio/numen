package query_test

import (
	"context"
	"errors"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/filechange"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/frontmatter"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/note/query"
	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
	"github.com/jiva-studio/numen/libs/shared/note/edit"
)

const testVaultID domain.VaultID = "vault-1"

func getTestVault() domain.Vault {
	return domain.Vault{ID: testVaultID, Name: "Garden", Path: "/vaults/garden"}
}

type stubLinkBatches struct {
	links     map[string][]domain.ResolvedLink
	backlinks map[string][]domain.ResolvedLink
	linksErr  error
	backErr   error
}

func (s *stubLinkBatches) ListLinksOf(_ context.Context, _ domain.VaultID, paths []string) (map[string][]domain.ResolvedLink, error) {
	if s.linksErr != nil {
		return nil, s.linksErr
	}
	out := make(map[string][]domain.ResolvedLink, len(paths))
	for _, p := range paths {
		out[p] = s.links[p]
	}
	return out, nil
}

func (s *stubLinkBatches) ListBacklinksOf(_ context.Context, _ domain.VaultID, paths []string) (map[string][]domain.ResolvedLink, error) {
	if s.backErr != nil {
		return nil, s.backErr
	}
	out := make(map[string][]domain.ResolvedLink, len(paths))
	for _, p := range paths {
		out[p] = s.backlinks[p]
	}
	return out, nil
}

type stubNoteRefs struct {
	notes map[string]domain.NoteRef
	err   error
}

func (s stubNoteRefs) GetNotes(_ context.Context, _ domain.VaultID, paths []string) (map[string]domain.NoteRef, error) {
	if s.err != nil {
		return nil, s.err
	}
	out := make(map[string]domain.NoteRef, len(paths))
	for _, p := range paths {
		if ref, ok := s.notes[p]; ok {
			out[p] = ref
		}
	}
	return out, nil
}

type stubNoteTypes struct {
	types map[string]domain.NoteType
	err   error
}

func (s stubNoteTypes) GetTypes(_ context.Context, _ domain.VaultID, paths []string) (map[string]domain.NoteType, error) {
	if s.err != nil {
		return nil, s.err
	}
	out := make(map[string]domain.NoteType, len(paths))
	for _, p := range paths {
		if typ, ok := s.types[p]; ok {
			out[p] = typ
		}
	}
	return out, nil
}

type stubTabKinds struct {
	kinds map[string]string
	err   error
}

func (s stubTabKinds) ListTabKinds(_ context.Context, _ domain.Vault, paths []string) (map[string]string, error) {
	if s.err != nil {
		return nil, s.err
	}
	out := make(map[string]string, len(paths))
	for _, p := range paths {
		if k, ok := s.kinds[p]; ok {
			out[p] = k
		}
	}
	return out, nil
}

type stubLinkQueries struct {
	links     map[string][]domain.ResolvedLink
	backlinks map[string][]domain.ResolvedLink
	resolved  map[string]domain.ResolvedLink
	linksErr  error
	backErr   error
	resErr    error
	failOn    string
}

func (s *stubLinkQueries) ListLinks(_ context.Context, _ domain.VaultID, from string) ([]domain.ResolvedLink, error) {
	if s.linksErr != nil && (s.failOn == "" || s.failOn == from) {
		return nil, s.linksErr
	}
	return s.links[from], nil
}

func (s *stubLinkQueries) ListBacklinks(_ context.Context, _ domain.VaultID, to string) ([]domain.ResolvedLink, error) {
	if s.backErr != nil {
		return nil, s.backErr
	}
	return s.backlinks[to], nil
}

func (s *stubLinkQueries) ResolveLinks(_ context.Context, _ domain.VaultID, _ string, _ []string) (map[string]domain.ResolvedLink, error) {
	if s.resErr != nil {
		return nil, s.resErr
	}
	return s.resolved, nil
}

type stubFeed struct {
	head       filechange.Head
	changes    []filechange.Change
	headErr    error
	changesErr error
}

func (s stubFeed) GetHead(_ context.Context, _ domain.VaultID) (filechange.Head, error) {
	return s.head, s.headErr
}

func (s stubFeed) ListFileChanges(_ context.Context, _ domain.VaultID, _ []string, _, _ int64, _ int) ([]filechange.Change, error) {
	return s.changes, s.changesErr
}

type stubFrontmatter struct {
	notes []frontmatter.Note
	err   error
}

func (s stubFrontmatter) ListFrontmatter(_ context.Context, _ domain.VaultID, _ frontmatter.Query) ([]frontmatter.Note, error) {
	return s.notes, s.err
}

type stubFocus struct {
	focused []domain.Place
	err     error
}

func (s *stubFocus) FocusPlace(_ context.Context, place domain.Place) error {
	if s.err != nil {
		return s.err
	}
	s.focused = append(s.focused, place)
	return nil
}

type stubVaultLookup struct {
	vaults []domain.Vault
	err    error
}

func (s stubVaultLookup) FindVault(nameOrPath string) (domain.Vault, bool, error) {
	if s.err != nil {
		return domain.Vault{}, false, s.err
	}
	for _, v := range s.vaults {
		if v.Name == nameOrPath || v.Path == nameOrPath {
			return v, true, nil
		}
	}
	return domain.Vault{}, false, nil
}

func (s stubVaultLookup) List() ([]domain.Vault, error) {
	return s.vaults, s.err
}

type stubOpeningNote struct {
	ref   domain.NoteRef
	found bool
	err   error
}

func (s stubOpeningNote) GetOpeningNote(_ context.Context, _ domain.VaultID) (domain.NoteRef, bool, error) {
	return s.ref, s.found, s.err
}

type stubNamedPaths struct {
	paths []string
	err   error
}

func (s stubNamedPaths) ListNamedPaths(_ context.Context, _ domain.VaultID, _ string) ([]string, error) {
	return s.paths, s.err
}

type stubTypedPaths struct {
	paths []string
	err   error
}

func (s stubTypedPaths) ListPathsOfType(_ context.Context, _ domain.VaultID, _ domain.NoteType) ([]string, error) {
	return s.paths, s.err
}

func mkLink(from, to string, vault domain.VaultID, role domain.LinkRole) domain.ResolvedLink {
	return domain.ResolvedLink{
		Link:    domain.Link{Role: role},
		From:    from,
		To:      to,
		ToVault: vault,
	}
}

func TestListRelatedNotesAndGetRelatedNotesView(t *testing.T) {
	batches := &stubLinkBatches{
		links: map[string][]domain.ResolvedLink{
			"focus.md": {
				mkLink("focus.md", "parent.md", testVaultID, domain.RoleParent),
				mkLink("focus.md", "child.md", testVaultID, domain.RoleChild),
				mkLink("focus.md", "jump.md", testVaultID, domain.RoleJump),
				mkLink("focus.md", "ref.md", testVaultID, domain.RoleRef),
				mkLink("focus.md", "attach.png", testVaultID, domain.RoleAttachment),
				mkLink("focus.md", "other.md", "other-vault", domain.RoleRef),
				mkLink("focus.md", "focus.md", testVaultID, domain.RoleRef),
			},
			"parent.md": {
				mkLink("parent.md", "focus.md", testVaultID, domain.RoleChild),
				mkLink("parent.md", "sibling.md", testVaultID, domain.RoleChild),
				mkLink("parent.md", "grandparent.md", testVaultID, domain.RoleParent),
			},
			"child.md": {
				mkLink("child.md", "focus.md", testVaultID, domain.RoleParent),
				mkLink("child.md", "grandchild.md", testVaultID, domain.RoleChild),
			},
			"jump.md": {
				mkLink("jump.md", "focus.md", testVaultID, domain.RoleJump),
				mkLink("jump.md", "undrawn.md", testVaultID, domain.RoleJump),
			},
		},
		backlinks: map[string][]domain.ResolvedLink{
			"focus.md": {
				mkLink("ref.md", "focus.md", testVaultID, domain.RoleRef),
				mkLink("child2.md", "focus.md", testVaultID, domain.RoleParent),
				mkLink("parent2.md", "focus.md", testVaultID, domain.RoleChild),
				mkLink("jump.md", "focus.md", testVaultID, domain.RoleJump),
				mkLink("img.md", "focus.md", testVaultID, domain.RoleAttachment),
			},
		},
	}

	notes := stubNoteRefs{notes: map[string]domain.NoteRef{
		"focus.md":       {Path: "focus.md", Title: "Focus"},
		"parent.md":      {Path: "parent.md", Title: "Parent"},
		"parent2.md":     {Path: "parent2.md", Title: "Parent 2"},
		"child.md":       {Path: "child.md", Title: "Child"},
		"child2.md":      {Path: "child2.md", Title: "Child 2"},
		"sibling.md":     {Path: "sibling.md", Title: "Sibling"},
		"jump.md":        {Path: "jump.md", Title: "Jump"},
		"ref.md":         {Path: "ref.md", Title: "Ref"},
		"grandparent.md": {Path: "grandparent.md", Title: "Grandparent"},
		"grandchild.md":  {Path: "grandchild.md", Title: "Grandchild"},
	}}
	types := stubNoteTypes{types: map[string]domain.NoteType{
		"focus.md":  "concept",
		"parent.md": "topic",
	}}
	tabKinds := stubTabKinds{kinds: map[string]string{
		"focus.md":  "note",
		"parent.md": "note",
	}}

	viewUC := query.NewGetRelatedNotesView(batches, notes, types, tabKinds)

	// Empty paths
	empty, err := viewUC.Execute(t.Context(), getTestVault(), nil, domain.DepthNear)
	if err != nil || len(empty) != 0 {
		t.Fatalf("empty paths gave %+v, %v", empty, err)
	}

	// DepthFar with both a known focus and an unknown focus
	views, err := viewUC.Execute(t.Context(), getTestVault(), []string{"focus.md", "missing.md"}, domain.DepthFar)
	if err != nil {
		t.Fatal(err)
	}
	if len(views) != 2 {
		t.Fatalf("expected 2 views, got %d", len(views))
	}
	if views[0].Focus.Path != "focus.md" || len(views[0].Related) == 0 || len(views[0].Connections) == 0 {
		t.Fatalf("unexpected focus view: %+v", views[0])
	}
	if views[1].Focus.Path != "" {
		t.Fatalf("expected empty graph for missing note, got %+v", views[1])
	}
	if views[0].Types["focus.md"] != "concept" || views[0].TabKinds["focus.md"] != "note" {
		t.Fatalf("unexpected metadata: types=%v tabKinds=%v", views[0].Types, views[0].TabKinds)
	}

	// Verify ref.md got DirectionBoth and sibling.md got RelationSibling.
	var foundRef, foundSibling, foundGrandparent bool
	for _, r := range views[0].Related {
		if r.Path == "ref.md" && r.RelatedTo == "" && r.Direction == domain.DirectionBoth {
			foundRef = true
		}
		if r.Path == "sibling.md" && r.RelatedTo == "" && r.Relation == domain.RelationSibling {
			foundSibling = true
		}
		if r.Path == "grandparent.md" && r.RelatedTo == "parent.md" {
			foundGrandparent = true
		}
	}
	if !foundRef || !foundSibling || !foundGrandparent {
		t.Fatalf("missing expected relations: ref=%v sibling=%v grandparent=%v in %+v", foundRef, foundSibling, foundGrandparent, views[0].Related)
	}

	// Rank upgrade: note first seen as reference, then as parent.
	rankBatches := &stubLinkBatches{
		links: map[string][]domain.ResolvedLink{
			"a.md": {
				mkLink("a.md", "b.md", testVaultID, domain.RoleRef),
				mkLink("a.md", "b.md", testVaultID, domain.RoleParent),
			},
		},
	}
	rankNotes := stubNoteRefs{notes: map[string]domain.NoteRef{
		"a.md": {Path: "a.md"},
		"b.md": {Path: "b.md"},
	}}
	graphs, err := query.NewListRelatedNotes(rankBatches, rankNotes).Execute(t.Context(), getTestVault(), []string{"a.md"}, domain.DepthNear)
	if err != nil || len(graphs) != 1 || len(graphs[0].Related) != 1 || graphs[0].Related[0].Relation != domain.RelationParent {
		t.Fatalf("rank upgrade gave %+v, %v", graphs, err)
	}
}

func TestGetRelatedNotesViewErrorPropagation(t *testing.T) {
	boom := errors.New("boom")
	vault := getTestVault()
	okNotes := stubNoteRefs{notes: map[string]domain.NoteRef{"a.md": {Path: "a.md"}}}
	okTypes := stubNoteTypes{}
	okTabs := stubTabKinds{}

	if _, err := query.NewGetRelatedNotesView(&stubLinkBatches{linksErr: boom}, okNotes, okTypes, okTabs).
		Execute(t.Context(), vault, []string{"a.md"}, domain.DepthNear); !errors.Is(err, boom) {
		t.Errorf("linksErr: got %v", err)
	}
	if _, err := query.NewGetRelatedNotesView(&stubLinkBatches{backErr: boom}, okNotes, okTypes, okTabs).
		Execute(t.Context(), vault, []string{"a.md"}, domain.DepthNear); !errors.Is(err, boom) {
		t.Errorf("backErr: got %v", err)
	}
	if _, err := query.NewGetRelatedNotesView(&stubLinkBatches{}, stubNoteRefs{err: boom}, okTypes, okTabs).
		Execute(t.Context(), vault, []string{"a.md"}, domain.DepthNear); !errors.Is(err, boom) {
		t.Errorf("notesErr: got %v", err)
	}
	if _, err := query.NewGetRelatedNotesView(&stubLinkBatches{}, okNotes, stubNoteTypes{err: boom}, okTabs).
		Execute(t.Context(), vault, []string{"a.md"}, domain.DepthNear); !errors.Is(err, boom) {
		t.Errorf("typesErr: got %v", err)
	}
	if _, err := query.NewGetRelatedNotesView(&stubLinkBatches{}, okNotes, okTypes, stubTabKinds{err: boom}).
		Execute(t.Context(), vault, []string{"a.md"}, domain.DepthNear); !errors.Is(err, boom) {
		t.Errorf("tabKindsErr: got %v", err)
	}
}

func TestReadFrontmatter(t *testing.T) {
	defaults := query.GetFrontmatterLimits()
	if defaults.PageSize <= 0 || defaults.MaxPaths <= 0 || defaults.MaxKeys <= 0 {
		t.Fatalf("unexpected default limits: %+v", defaults)
	}

	limits := query.FrontmatterLimits{PageSize: 2, MaxPaths: 2, MaxKeys: 2}
	feed := stubFeed{head: filechange.Head{Cursor: filechange.Cursor{FeedID: "f1", Seq: 5}}}
	fm := stubFrontmatter{notes: []frontmatter.Note{{Path: "a.md"}, {Path: "b.md"}}}
	uc := query.NewReadFrontmatter(fm, feed, limits)

	// Validation errors
	if _, err := uc.Execute(t.Context(), getTestVault(), frontmatter.Query{Paths: []string{"a", "b", "c"}}); !errors.Is(err, frontmatter.ErrInvalidQuery) {
		t.Errorf("too many paths: %v", err)
	}
	if _, err := uc.Execute(t.Context(), getTestVault(), frontmatter.Query{Keys: []string{"k1", "k2", "k3"}}); !errors.Is(err, frontmatter.ErrInvalidQuery) {
		t.Errorf("too many keys: %v", err)
	}
	if _, err := uc.Execute(t.Context(), getTestVault(), frontmatter.Query{Limit: -1}); !errors.Is(err, frontmatter.ErrInvalidQuery) {
		t.Errorf("negative limit: %v", err)
	}
	if _, err := uc.Execute(t.Context(), getTestVault(), frontmatter.Query{Limit: 3}); !errors.Is(err, frontmatter.ErrInvalidQuery) {
		t.Errorf("limit over page size: %v", err)
	}

	// Default limit (0 -> 2) with full page sets After
	page, err := uc.Execute(t.Context(), getTestVault(), frontmatter.Query{})
	if err != nil {
		t.Fatal(err)
	}
	if page.Cursor.Seq != 5 || len(page.Notes) != 2 || page.After != "b.md" {
		t.Fatalf("unexpected full page: %+v", page)
	}

	// Error propagation
	boom := errors.New("boom")
	if _, err := query.NewReadFrontmatter(fm, stubFeed{headErr: boom}, limits).Execute(t.Context(), getTestVault(), frontmatter.Query{}); !errors.Is(err, boom) {
		t.Errorf("headErr: %v", err)
	}
	if _, err := query.NewReadFrontmatter(stubFrontmatter{err: boom}, feed, limits).Execute(t.Context(), getTestVault(), frontmatter.Query{}); !errors.Is(err, boom) {
		t.Errorf("listErr: %v", err)
	}
}

func TestListFileChangesAcceptsIndexedFiles(t *testing.T) {
	head := filechange.Head{Cursor: filechange.Cursor{FeedID: "garden", Seq: 2}}
	uc := query.NewListFileChanges(stubFeed{
		head: head,
		changes: []filechange.Change{
			{SourceID: 7, Path: "river.md", Event: "file.indexed", Seq: 2},
		},
	})
	page, err := uc.Execute(t.Context(), getTestVault(), filechange.Query{
		Events: []string{"file.indexed", "file.removed"},
		Since:  filechange.Cursor{FeedID: "garden", Seq: 1},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Changes) != 1 || page.Changes[0].SourceID != 7 || page.Next != head.Cursor {
		t.Fatalf("unexpected page: %+v", page)
	}
}

func TestListFileChanges(t *testing.T) {
	validEvents := []string{manifest.EventFileAdded}
	head := filechange.Head{Cursor: filechange.Cursor{FeedID: "f1", Seq: 10}, TrimmedSeq: 2}
	uc := query.NewListFileChanges(stubFeed{
		head: head,
		changes: []filechange.Change{
			{Path: "a.md", Seq: 4},
			{Path: "b.md", Seq: 5},
			{Path: "c.md", Seq: 6},
		},
	})

	// Validation errors
	if _, err := uc.Execute(t.Context(), getTestVault(), filechange.Query{Events: validEvents, Limit: -1}); !errors.Is(err, filechange.ErrInvalidQuery) {
		t.Errorf("negative limit: %v", err)
	}
	if _, err := uc.Execute(t.Context(), getTestVault(), filechange.Query{Events: validEvents, Limit: query.FileChangePageSize + 1}); !errors.Is(err, filechange.ErrInvalidQuery) {
		t.Errorf("limit over page size: %v", err)
	}
	if _, err := uc.Execute(t.Context(), getTestVault(), filechange.Query{}); !errors.Is(err, filechange.ErrInvalidQuery) {
		t.Errorf("empty events: %v", err)
	}
	if _, err := uc.Execute(t.Context(), getTestVault(), filechange.Query{Events: []string{"unknown.event"}}); !errors.Is(err, filechange.ErrInvalidQuery) {
		t.Errorf("unknown event: %v", err)
	}

	// Reset cursor
	resetPage, err := uc.Execute(t.Context(), getTestVault(), filechange.Query{
		Events: validEvents,
		Since:  filechange.Cursor{FeedID: "old-feed", Seq: 5},
	})
	if err != nil || !resetPage.IsReset || resetPage.Next != head.Cursor {
		t.Fatalf("unexpected reset page: %+v, %v", resetPage, err)
	}

	// HasMore == true when len(changes) > limit
	morePage, err := uc.Execute(t.Context(), getTestVault(), filechange.Query{
		Events: validEvents,
		Since:  filechange.Cursor{FeedID: "f1", Seq: 3},
		Limit:  2,
	})
	if err != nil || !morePage.HasMore || len(morePage.Changes) != 2 || morePage.Next.Seq != 5 {
		t.Fatalf("unexpected morePage: %+v, %v", morePage, err)
	}

	// HasMore == false with default limit (0 -> FileChangePageSize)
	donePage, err := uc.Execute(t.Context(), getTestVault(), filechange.Query{
		Events: validEvents,
		Since:  filechange.Cursor{FeedID: "f1", Seq: 3},
	})
	if err != nil || donePage.HasMore || len(donePage.Changes) != 3 || donePage.Next != head.Cursor {
		t.Fatalf("unexpected donePage: %+v, %v", donePage, err)
	}

	// IsTaken keeps the changes of the page it answers true for, and the cursor moves past the others
	takenPage, err := uc.Execute(t.Context(), getTestVault(), filechange.Query{
		Events:  validEvents,
		Since:   filechange.Cursor{FeedID: "f1", Seq: 3},
		Limit:   2,
		IsTaken: func(one filechange.Change) bool { return one.Path != "a.md" },
	})
	if err != nil || len(takenPage.Changes) != 1 || takenPage.Changes[0].Path != "b.md" || !takenPage.HasMore || takenPage.Next.Seq != 5 {
		t.Fatalf("unexpected takenPage: %+v, %v", takenPage, err)
	}

	// Error propagation
	boom := errors.New("boom")
	if _, err := query.NewListFileChanges(stubFeed{headErr: boom}).
		Execute(t.Context(), getTestVault(), filechange.Query{Events: validEvents}); !errors.Is(err, boom) {
		t.Errorf("headErr: %v", err)
	}
	qSince := filechange.Query{Events: validEvents, Since: filechange.Cursor{FeedID: "f1", Seq: 3}}
	if _, err := query.NewListFileChanges(stubFeed{head: head, changesErr: boom}).
		Execute(t.Context(), getTestVault(), qSince); !errors.Is(err, boom) {
		t.Errorf("changesErr: %v", err)
	}
}

func TestFocusNote(t *testing.T) {
	notes := stubNoteRefs{notes: map[string]domain.NoteRef{"a.md": {Path: "a.md", Title: "A"}}}
	focus := &stubFocus{}
	uc := query.NewFocusNote(notes, focus)

	if _, err := uc.Execute(t.Context(), getTestVault(), ""); !errors.Is(err, query.ErrNoNotePath) {
		t.Errorf("empty path: %v", err)
	}
	if _, err := uc.Execute(t.Context(), getTestVault(), "missing.md"); !errors.Is(err, edit.ErrNotExist) {
		t.Errorf("missing path: %v", err)
	}
	ref, err := uc.Execute(t.Context(), getTestVault(), "a.md")
	if err != nil || ref.Path != "a.md" || len(focus.focused) != 1 || focus.focused[0].Path != "a.md" {
		t.Fatalf("happy path: ref=%+v focused=%+v err=%v", ref, focus.focused, err)
	}

	boom := errors.New("boom")
	if _, err := query.NewFocusNote(stubNoteRefs{err: boom}, focus).Execute(t.Context(), getTestVault(), "a.md"); !errors.Is(err, boom) {
		t.Errorf("query err: %v", err)
	}
	if _, err := query.NewFocusNote(notes, &stubFocus{err: boom}).Execute(t.Context(), getTestVault(), "a.md"); !errors.Is(err, boom) {
		t.Errorf("focus err: %v", err)
	}
}

func TestLinkAndMetadataQueryUseCases(t *testing.T) {
	boom := errors.New("boom")
	lq := &stubLinkQueries{
		links: map[string][]domain.ResolvedLink{
			"a.md": {{Link: domain.Link{Role: domain.RoleChild, Type: "part"}, From: "a.md", To: "b.md", ToVault: testVaultID}},
			"b.md": {{Link: domain.Link{Role: domain.RoleParent, Type: "part"}, From: "b.md", To: "a.md", ToVault: testVaultID}},
		},
		backlinks: map[string][]domain.ResolvedLink{
			"b.md": {mkLink("a.md", "b.md", testVaultID, domain.RoleChild)},
		},
		resolved: map[string]domain.ResolvedLink{
			"b": {From: "a.md", To: "b.md", ToVault: testVaultID},
		},
	}

	// GetConnection
	conn, err := query.NewGetConnection(lq).Execute(t.Context(), getTestVault(), "a.md", "b.md", "part")
	if err != nil || conn.AB == nil || conn.BA == nil {
		t.Fatalf("GetConnection gave %+v, %v", conn, err)
	}
	if _, err := query.NewGetConnection(&stubLinkQueries{linksErr: boom, failOn: "a.md"}).Execute(t.Context(), getTestVault(), "a.md", "b.md", ""); !errors.Is(err, boom) {
		t.Errorf("GetConnection first err: %v", err)
	}
	if _, err := query.NewGetConnection(&stubLinkQueries{linksErr: boom, failOn: "b.md"}).Execute(t.Context(), getTestVault(), "a.md", "b.md", ""); !errors.Is(err, boom) {
		t.Errorf("GetConnection second err: %v", err)
	}

	// ShowLinks & ShowLinksByName
	show := query.NewShowLinks(lq)
	nl, err := show.Execute(t.Context(), getTestVault(), "b.md")
	if err != nil || nl.Vault.ID != testVaultID || len(nl.Links) != 1 || len(nl.Backlinks) != 1 {
		t.Fatalf("ShowLinks gave %+v, %v", nl, err)
	}
	if _, err := query.NewShowLinks(&stubLinkQueries{linksErr: boom}).Execute(t.Context(), getTestVault(), "b.md"); !errors.Is(err, boom) {
		t.Errorf("ShowLinks linksErr: %v", err)
	}
	if nl, err := query.NewShowLinks(&stubLinkQueries{backErr: boom, links: lq.links}).Execute(t.Context(), getTestVault(), "b.md"); !errors.Is(err, boom) || nl.Links != nil {
		t.Errorf("ShowLinks backErr: %+v, %v", nl, err)
	}

	byName := query.NewShowLinksByName(stubVaultLookup{vaults: []domain.Vault{getTestVault()}}, show)
	if nl, err := byName.ExecuteByName(t.Context(), "Garden", "b.md"); err != nil || nl.Vault.ID != testVaultID {
		t.Fatalf("ShowLinksByName gave %+v, %v", nl, err)
	}
	if _, err := byName.ExecuteByName(t.Context(), "Missing", "b.md"); err == nil {
		t.Error("ShowLinksByName missing vault returned nil")
	}

	// ListBacklinks & ListLinks
	backlinks, err := query.NewListBacklinks(lq).Execute(t.Context(), getTestVault(), "b.md")
	if err != nil || len(backlinks) != 1 || backlinks[0].SourceRole != domain.RoleParent {
		t.Fatalf("ListBacklinks gave %+v, %v", backlinks, err)
	}
	if _, err := query.NewListBacklinks(&stubLinkQueries{backErr: boom}).Execute(t.Context(), getTestVault(), "b.md"); !errors.Is(err, boom) {
		t.Errorf("ListBacklinks err: %v", err)
	}
	if links, err := query.NewListLinks(lq).Execute(t.Context(), getTestVault(), "a.md"); err != nil || len(links) != 1 {
		t.Fatalf("ListLinks gave %+v, %v", links, err)
	}

	// ResolveLinks & ResolveVaultLinks
	resolve := query.NewResolveLinks(lq)
	if res, err := resolve.Execute(t.Context(), testVaultID, "a.md", []string{"b"}); err != nil || len(res) != 1 {
		t.Fatalf("ResolveLinks gave %+v, %v", res, err)
	}
	if listed, err := resolve.ListResolved(t.Context(), testVaultID, "a.md", []string{"x", "b", "b"}); err != nil || len(listed) != 1 || listed[0].Address != "b" {
		t.Fatalf("ListResolved gave %+v, %v, want b once and x omitted", listed, err)
	}
	rvl := query.NewResolveVaultLinks(stubVaultLookup{vaults: []domain.Vault{getTestVault()}}, resolve)
	if res, err := rvl.Execute(t.Context(), testVaultID, "a.md", []string{"b"}); err != nil || len(res) != 1 {
		t.Fatalf("ResolveVaultLinks gave %+v, %v", res, err)
	}
	if _, err := rvl.Execute(t.Context(), "unknown", "a.md", []string{"b"}); !errors.Is(err, query.ErrUnknownVault) {
		t.Errorf("ResolveVaultLinks unknown vault: %v", err)
	}
	if _, err := query.NewResolveVaultLinks(stubVaultLookup{err: boom}, resolve).Execute(t.Context(), testVaultID, "a.md", []string{"b"}); !errors.Is(err, boom) {
		t.Errorf("ResolveVaultLinks list err: %v", err)
	}

	// GetNotes, GetOpeningNote, GetTypes, ListNamedPaths, ListPathsOfType
	vault := getTestVault()
	if got, err := query.NewGetNotes(stubNoteRefs{notes: map[string]domain.NoteRef{"a.md": {Path: "a.md"}}}).
		Execute(t.Context(), vault, []string{"a.md"}); err != nil || len(got) != 1 {
		t.Fatalf("GetNotes gave %+v, %v", got, err)
	}
	if ref, ok, err := query.NewGetOpeningNote(stubOpeningNote{ref: domain.NoteRef{Path: "a.md"}, found: true}).
		Execute(t.Context(), vault); err != nil || !ok || ref.Path != "a.md" {
		t.Fatalf("GetOpeningNote gave %+v, %v, %v", ref, ok, err)
	}
	if got, err := query.NewGetTypes(stubNoteTypes{types: map[string]domain.NoteType{"a.md": "note"}}).
		Execute(t.Context(), vault, []string{"a.md"}); err != nil || got["a.md"] != "note" {
		t.Fatalf("GetTypes gave %+v, %v", got, err)
	}
	var nilNamed *query.ListNamedPaths
	if got, err := nilNamed.Execute(t.Context(), getTestVault(), "a"); err != nil || got != nil {
		t.Fatalf("nil ListNamedPaths gave %+v, %v", got, err)
	}
	namedUC := query.NewListNamedPaths(stubNamedPaths{paths: []string{"a.md"}})
	if got, err := namedUC.Execute(t.Context(), getTestVault(), ""); err != nil || got != nil {
		t.Fatalf("empty name ListNamedPaths gave %+v, %v", got, err)
	}
	if got, err := namedUC.Execute(t.Context(), getTestVault(), "a"); err != nil || len(got) != 1 {
		t.Fatalf("ListNamedPaths gave %+v, %v", got, err)
	}
	if got, err := query.NewListPathsOfType(stubTypedPaths{paths: []string{"a.md"}}).Execute(t.Context(), getTestVault(), "article"); err != nil || len(got) != 1 {
		t.Fatalf("ListPathsOfType gave %+v, %v", got, err)
	}
}
