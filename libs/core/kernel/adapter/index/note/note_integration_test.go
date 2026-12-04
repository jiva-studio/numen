package note_test

import (
	"context"
	"database/sql"
	"errors"
	"math"
	"path/filepath"
	"slices"
	"testing"
	"time"

	_ "modernc.org/sqlite"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/index"
	"github.com/jiva-studio/numen/libs/core/kernel/adapter/index/changefeed"
	"github.com/jiva-studio/numen/libs/core/kernel/adapter/index/note"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/frontmatter"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/searchquery"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

const (
	vaultOne     domain.VaultID = "01VAULTNOTEONE000000000000"
	vaultTwo     domain.VaultID = "01VAULTNOTETWO000000000000"
	unknownVault domain.VaultID = "01VAULTUNKNOWN000000000000"
)

func getFixedModTime() time.Time { return time.Date(2025, 3, 15, 10, 0, 0, 0, time.UTC) }

func openNoteDB(t *testing.T) *sql.DB {
	t.Helper()
	path := filepath.Join(t.TempDir(), "index.db")
	idx, err := index.Open(t.Context(), path, index.DisableSync())
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range []domain.VaultID{vaultOne, vaultTwo} {
		if err := idx.Vaults().Register(t.Context(), v); err != nil {
			t.Fatal(err)
		}
	}
	if err := idx.Close(); err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite", path+"?_pragma=busy_timeout(5000)&_pragma=foreign_keys(1)")
	if err != nil {
		t.Fatal(err)
	}
	testsupport.CloseAfter(t, db)
	return db
}

func seedVault(t *testing.T, repo *note.Repository) {
	t.Helper()
	notes := []domain.NoteChunks{
		{
			Note: domain.Note{
				FileStat: domain.FileStat{Path: "alpha.md", Size: 120, ModTime: getFixedModTime(), Hash: "h-alpha"},
				Title:    "Alpha Guide",
				Type:     "article",
				ID:       "note-alpha",
				Frontmatter: map[string]any{
					"count":   42,
					"ratio":   3.5,
					"active":  true,
					"draft":   false,
					"empty":   nil,
					"author":  "Ada",
					"tags":    []any{"go", 1, 2.5, true, nil, map[string]any{"k": "v"}},
					"nested":  map[string]any{"depth": 2, "scale": 1.25},
					"summary": "intro",
				},
				Links: []domain.Link{
					// Duplicate ref + parent to beta.md exercises dedupe upgrade.
					{Target: domain.Address{Scheme: domain.SchemeName, Value: "beta"}, Role: domain.RoleRef},
					{Target: domain.Address{Scheme: domain.SchemeName, Value: "beta"}, Role: domain.RoleParent, Type: "series", Note: "root", Label: "Beta"},
					// Multiple note-ID targets exercise preloadIdentifiers.
					{Target: domain.Address{Scheme: domain.SchemeNote, Value: "note-beta"}, Role: domain.RoleJump},
					{Target: domain.Address{Scheme: domain.SchemeNote, Value: "note-other-vault"}, Role: domain.RoleRef},
					{Target: domain.Address{Scheme: domain.SchemeNote, Value: "note-missing"}, Role: domain.RoleRef},
					// Unresolved name links (duplicate exercises dedupe of unresolved links).
					{Target: domain.Address{Scheme: domain.SchemeName, Value: "ghost"}, Role: domain.RoleRef},
					{Target: domain.Address{Scheme: domain.SchemeName, Value: "ghost"}, Role: domain.RoleRef},
					// Ambiguous link to dup.md in two folders.
					{Target: domain.Address{Scheme: domain.SchemeName, Value: "dup"}, Role: domain.RoleRef},
					// External URL scheme.
					{Target: domain.Address{Scheme: "https", Value: "example.com"}, Role: domain.RoleRef},
				},
				Problems: []string{"duplicate heading"},
			},
			Headings: []domain.Heading{
				{Line: 1, Level: 1, Text: "Alpha Overview"},
				{Line: 10, Level: 2, Text: "Quick Setup"},
			},
			Chunks: []domain.Chunk{
				{Start: 0, Length: 20, Text: "Alpha body content."},
			},
			Recipe: "v1",
		},
		{
			Note: domain.Note{
				FileStat: domain.FileStat{Path: "sub/beta.md", Size: 80, ModTime: getFixedModTime(), Hash: "h-beta"},
				Title:    "Beta Notes",
				ID:       "note-beta",
				Links: []domain.Link{
					{Target: domain.Address{Scheme: domain.SchemeName, Value: "alpha"}, Role: domain.RoleChild},
					{Target: domain.Address{Scheme: domain.SchemeNote, Value: "note-alpha"}, Role: domain.RoleRef},
				},
			},
			Headings: []domain.Heading{
				{Line: 1, Level: 1, Text: "Beta Section"},
			},
		},
		{
			Note: domain.Note{
				FileStat: domain.FileStat{Path: "a/dup.md", Size: 30, ModTime: getFixedModTime(), Hash: "h-dup1"},
				Title:    "Dup One",
				Type:     "concept",
			},
		},
		{
			Note: domain.Note{
				FileStat: domain.FileStat{Path: "b/dup.md", Size: 30, ModTime: getFixedModTime(), Hash: "h-dup2"},
				Title:    "Dup Two",
				Type:     "concept",
			},
		},
		{
			Note: domain.Note{
				FileStat:       domain.FileStat{Path: "broken.md", Size: 40, ModTime: getFixedModTime(), Hash: "h-broken"},
				Title:          "Broken FM",
				FrontmatterErr: "yaml: invalid syntax",
				Frontmatter:    map[string]any{"bad": math.NaN()},
			},
		},
	}
	if err := repo.Save(t.Context(), vaultOne, notes); err != nil {
		t.Fatal(err)
	}
	if err := repo.Save(t.Context(), vaultTwo, []domain.NoteChunks{
		{
			Note: domain.Note{
				FileStat: domain.FileStat{Path: "other.md", Size: 20, ModTime: getFixedModTime(), Hash: "h-other"},
				Title:    "Other Vault Note",
				ID:       "note-other-vault",
			},
		},
	}); err != nil {
		t.Fatal(err)
	}
}

func TestRepositorySaveUpdateRemoveAndNotifications(t *testing.T) {
	db := openNoteDB(t)
	var fmChanges note.FrontmatterChanges
	var feedChanges changefeed.Changes

	var fmEvents [][]string
	stopFM := fmChanges.Watch(vaultOne, func(paths []string) { fmEvents = append(fmEvents, paths) })
	stopOtherFM := fmChanges.Watch(vaultTwo, func([]string) { t.Error("unexpected vaultTwo fm notification") })
	defer stopOtherFM()

	var feedCount int
	stopFeed := feedChanges.Watch(vaultOne, func() { feedCount++ })
	defer stopFeed()

	repo := note.NewRepository(db).SetFrontmatterChanges(&fmChanges).SetChangeFeed(&feedChanges)

	// Empty Save / Remove are no-ops.
	if err := repo.Save(t.Context(), vaultOne, nil); err != nil {
		t.Fatal(err)
	}
	if err := repo.Remove(t.Context(), vaultOne, nil); err != nil {
		t.Fatal(err)
	}

	// Unknown vault fails.
	if err := repo.Save(t.Context(), unknownVault, []domain.NoteChunks{{Note: domain.Note{FileStat: domain.FileStat{Path: "x.md"}}}}); err == nil {
		t.Error("expected error saving into unknown vault")
	}
	if err := repo.Remove(t.Context(), unknownVault, []string{"x.md"}); err == nil {
		t.Error("expected error removing from unknown vault")
	}

	// Save initial note with frontmatter.
	n := domain.NoteChunks{
		Note: domain.Note{
			FileStat:    domain.FileStat{Path: "doc.md", Size: 50, ModTime: getFixedModTime(), Hash: "h1"},
			Title:       "Doc",
			Frontmatter: map[string]any{"k": "v1"},
			Problems:    []string{"p1"},
		},
		Headings: []domain.Heading{{Line: 1, Level: 1, Text: "H1"}},
	}
	if err := repo.Save(t.Context(), vaultOne, []domain.NoteChunks{n}); err != nil {
		t.Fatal(err)
	}
	if feedCount != 1 || len(fmEvents) != 1 || !slices.Equal(fmEvents[0], []string{"doc.md"}) {
		t.Fatalf("after initial save: feedCount=%d fmEvents=%v", feedCount, fmEvents)
	}

	// Update existing note (triggers clear_heading_names, clear_headings, clear_links, clear_problems).
	n.Note.Frontmatter = map[string]any{"k": "v2"}
	n.Note.FileStat.Hash = "h2"
	n.Note.FileStat.Size = 60
	if err := repo.Save(t.Context(), vaultOne, []domain.NoteChunks{n}); err != nil {
		t.Fatal(err)
	}
	if feedCount != 2 || len(fmEvents) != 2 {
		t.Fatalf("after update: feedCount=%d fmEvents=%v", feedCount, fmEvents)
	}

	// Remove existing note and a missing note.
	if err := repo.Remove(t.Context(), vaultOne, []string{"doc.md", "does-not-exist.md"}); err != nil {
		t.Fatal(err)
	}
	if feedCount != 3 || len(fmEvents) != 3 {
		t.Fatalf("after remove: feedCount=%d fmEvents=%v", feedCount, fmEvents)
	}

	stopFM()
	if err := repo.Save(t.Context(), vaultOne, []domain.NoteChunks{n}); err != nil {
		t.Fatal(err)
	}
	if len(fmEvents) != 3 {
		t.Fatalf("unsubscribed watcher received event: %v", fmEvents)
	}
}

func TestBufferedNoteRepository(t *testing.T) {
	db := openNoteDB(t)
	buffered := &note.BufferedNoteRepository{NoteRepository: note.NewRepository(db)}
	buffered.StartRecording()

	n := domain.NoteChunks{Note: domain.Note{FileStat: domain.FileStat{Path: "a.md", Size: 10, ModTime: getFixedModTime()}}}
	if err := buffered.Save(t.Context(), vaultOne, []domain.NoteChunks{n, n}); err != nil {
		t.Fatal(err)
	}
	if err := buffered.Remove(t.Context(), vaultOne, []string{"a.md", "b.md"}); err != nil {
		t.Fatal(err)
	}
	got := buffered.StopRecording()
	if !slices.Equal(got, []string{"a.md", "b.md"}) {
		t.Fatalf("recorded paths = %v, want [a.md b.md]", got)
	}

	// Recording after StopRecording is ignored.
	buffered.Record("c.md")
	if got := buffered.StopRecording(); len(got) != 0 {
		t.Fatalf("expected no paths after stop, got %v", got)
	}
}

func TestQueriesUncachedAndCached(t *testing.T) {
	db := openNoteDB(t)
	repo := note.NewRepository(db)
	seedVault(t, repo)

	cache := note.NewCache()
	uncached := note.NewQueries(db)
	cached := uncached.WithCache(cache)

	// Has, GetFileStats, GetSummary, ListNamedPaths, GetNameMatches, ListPathsOfType, GetHeadings, GetOpeningNote
	for _, q := range []*note.Queries{uncached, cached} {
		has, err := q.Has(t.Context(), vaultOne)
		if err != nil || !has {
			t.Fatalf("Has(vaultOne) = %v, %v", has, err)
		}
		hasUnknown, err := q.Has(t.Context(), unknownVault)
		if err != nil || hasUnknown {
			t.Fatalf("Has(unknown) = %v, %v", hasUnknown, err)
		}

		stats, err := q.GetFileStats(t.Context(), vaultOne)
		if err != nil || len(stats) != 5 {
			t.Fatalf("GetFileStats = %d, %v", len(stats), err)
		}

		summary, err := q.GetSummary(t.Context(), vaultOne)
		if err != nil || summary.Notes != 5 || summary.Headings != 3 {
			t.Fatalf("GetSummary = %+v, %v", summary, err)
		}
		if s, err := q.GetSummary(t.Context(), unknownVault); err != nil || s.Notes != 0 {
			t.Fatalf("GetSummary(unknown) = %+v, %v", s, err)
		}

		named, err := q.ListNamedPaths(t.Context(), vaultOne, "dup")
		if err != nil || len(named) != 2 {
			t.Fatalf("ListNamedPaths(dup) = %v, %v", named, err)
		}
		if named, err := q.ListNamedPaths(t.Context(), unknownVault, "dup"); err != nil || len(named) != 0 {
			t.Fatalf("ListNamedPaths(unknown) = %v, %v", named, err)
		}

		if _, err := q.GetNameMatches(t.Context(), vaultOne, "alpha", 0); err == nil {
			t.Error("GetNameMatches with limit=0 returned nil")
		}
		if matches, err := q.GetNameMatches(t.Context(), vaultOne, "   ", 5); err != nil || len(matches) != 0 {
			t.Fatalf("GetNameMatches(blank) = %v, %v", matches, err)
		}
		if matches, err := q.GetNameMatches(t.Context(), unknownVault, "alpha", 5); err != nil || len(matches) != 0 {
			t.Fatalf("GetNameMatches(unknown) = %v, %v", matches, err)
		}
		matches, err := q.GetNameMatches(t.Context(), vaultOne, "alpha", 10)
		if err != nil || len(matches) == 0 {
			t.Fatalf("GetNameMatches(alpha) = %+v, %v", matches, err)
		}

		// GetNotes (empty, unknown vault, cold + warm cache)
		if notes, err := q.GetNotes(t.Context(), vaultOne, nil); err != nil || len(notes) != 0 {
			t.Fatalf("GetNotes(nil) = %v, %v", notes, err)
		}
		if notes, err := q.GetNotes(t.Context(), unknownVault, []string{"alpha.md"}); err != nil || len(notes) != 0 {
			t.Fatalf("GetNotes(unknown) = %v, %v", notes, err)
		}
		for range 2 {
			notes, err := q.GetNotes(t.Context(), vaultOne, []string{"alpha.md", "alpha.md", "missing.md"})
			if err != nil || len(notes) != 1 || notes["alpha.md"].Title != "Alpha Guide" {
				t.Fatalf("GetNotes = %+v, %v", notes, err)
			}
		}

		// GetTypes (empty, unknown vault, cold + warm cache)
		if types, err := q.GetTypes(t.Context(), vaultOne, nil); err != nil || len(types) != 0 {
			t.Fatalf("GetTypes(nil) = %v, %v", types, err)
		}
		if types, err := q.GetTypes(t.Context(), unknownVault, []string{"alpha.md"}); err != nil || len(types) != 0 {
			t.Fatalf("GetTypes(unknown) = %v, %v", types, err)
		}
		for range 2 {
			types, err := q.GetTypes(t.Context(), vaultOne, []string{"alpha.md", "missing.md"})
			if err != nil || types["alpha.md"] != "article" {
				t.Fatalf("GetTypes = %+v, %v", types, err)
			}
		}

		// ListPathsOfType
		paths, err := q.ListPathsOfType(t.Context(), vaultOne, "concept")
		if err != nil || len(paths) != 2 {
			t.Fatalf("ListPathsOfType = %v, %v", paths, err)
		}
		if paths, err := q.ListPathsOfType(t.Context(), unknownVault, "concept"); err != nil || len(paths) != 0 {
			t.Fatalf("ListPathsOfType(unknown) = %v, %v", paths, err)
		}

		// GetHeadings
		if h, err := q.GetHeadings(t.Context(), vaultOne, nil); err != nil || len(h) != 0 {
			t.Fatalf("GetHeadings(nil) = %v, %v", h, err)
		}
		if h, err := q.GetHeadings(t.Context(), unknownVault, []string{"alpha.md"}); err != nil || len(h) != 0 {
			t.Fatalf("GetHeadings(unknown) = %v, %v", h, err)
		}
		headings, err := q.GetHeadings(t.Context(), vaultOne, []string{"alpha.md", "a/dup.md"})
		if err != nil || len(headings["alpha.md"]) != 2 || len(headings) != 1 {
			t.Fatalf("GetHeadings = %+v, %v", headings, err)
		}

		// GetOpeningNote
		ref, found, err := q.GetOpeningNote(t.Context(), vaultOne)
		if err != nil || !found || ref.Path == "" {
			t.Fatalf("GetOpeningNote = %+v, %v, %v", ref, found, err)
		}
		if _, found, err := q.GetOpeningNote(t.Context(), unknownVault); err != nil || found {
			t.Fatalf("GetOpeningNote(unknown) = %v, %v", found, err)
		}

		// GetHeads (empty, unknown vault, cold + warm cache)
		if heads, err := q.GetHeads(t.Context(), vaultOne, nil); err != nil || len(heads) != 0 {
			t.Fatalf("GetHeads(nil) = %v, %v", heads, err)
		}
		if heads, err := q.GetHeads(t.Context(), unknownVault, []string{"alpha.md"}); err != nil || len(heads) != 0 {
			t.Fatalf("GetHeads(unknown) = %v, %v", heads, err)
		}
		for range 2 {
			heads, err := q.GetHeads(t.Context(), vaultOne, []string{"alpha.md", "sub/beta.md", "missing.md"})
			if err != nil || len(heads) != 2 {
				t.Fatalf("GetHeads = %+v, %v", heads, err)
			}
			if heads["alpha.md"].Values["count"] != 42 || heads["alpha.md"].Values["ratio"] != 3.5 {
				t.Fatalf("unexpected head numbers: %+v", heads["alpha.md"].Values)
			}
		}

		// ListLinks, ResolveLinks, ListBacklinks
		if links, err := q.ListLinks(t.Context(), vaultOne, "missing.md"); err != nil || len(links) != 0 {
			t.Fatalf("ListLinks(missing) = %v, %v", links, err)
		}
		if links, err := q.ListLinks(t.Context(), unknownVault, "alpha.md"); err != nil || len(links) != 0 {
			t.Fatalf("ListLinks(unknown) = %v, %v", links, err)
		}
		links, err := q.ListLinks(t.Context(), vaultOne, "alpha.md")
		if err != nil || len(links) == 0 {
			t.Fatalf("ListLinks(alpha) = %+v, %v", links, err)
		}

		resolved, err := q.ResolveLinks(t.Context(), vaultOne, "alpha.md", []string{"beta", "beta", "note://note-beta", "note://note-missing", "ghost"})
		if err != nil || resolved["beta"].To != "sub/beta.md" || resolved["note://note-beta"].To != "sub/beta.md" {
			t.Fatalf("ResolveLinks = %+v, %v", resolved, err)
		}

		if bl, err := q.ListBacklinks(t.Context(), vaultOne, "missing.md"); err != nil || len(bl) != 0 {
			t.Fatalf("ListBacklinks(missing) = %v, %v", bl, err)
		}
		backlinks, err := q.ListBacklinks(t.Context(), vaultOne, "alpha.md")
		if err != nil || len(backlinks) != 2 {
			t.Fatalf("ListBacklinks(alpha) = %+v, %v", backlinks, err)
		}
	}

	// Nil cache Invalidate is safe; real cache Invalidate clears entries.
	var nilCache *note.Cache
	nilCache.Invalidate()
	cache.Invalidate()
}

func TestQueryReadsFrontmatterPropertiesHeadingsAndBatches(t *testing.T) {
	db := openNoteDB(t)
	seedVault(t, note.NewRepository(db))

	uncached := note.NewQueryReads(db)
	cache := note.NewCache()
	cached := uncached.WithCache(cache)

	// ListFrontmatter: unknown vault, After/Limit scan, Paths scan, Keys filter
	if notes, err := uncached.ListFrontmatter(t.Context(), unknownVault, frontmatter.Query{Limit: 10}); err != nil || len(notes) != 0 {
		t.Fatalf("ListFrontmatter(unknown) = %v, %v", notes, err)
	}
	allFM, err := uncached.ListFrontmatter(t.Context(), vaultOne, frontmatter.Query{Limit: 10})
	if err != nil || len(allFM) != 5 {
		t.Fatalf("ListFrontmatter(all) = %d, %v", len(allFM), err)
	}
	byPaths, err := uncached.ListFrontmatter(t.Context(), vaultOne, frontmatter.Query{
		Paths: []string{"sub/beta.md", "alpha.md", "alpha.md", "missing.md", "a/dup.md"},
		After: "a/dup.md",
		Keys:  []string{"author", "missing"},
		Limit: 1,
	})
	if err != nil || len(byPaths) != 1 || byPaths[0].Path != "alpha.md" || byPaths[0].Values["author"] != "Ada" {
		t.Fatalf("ListFrontmatter(byPaths) = %+v, %v", byPaths, err)
	}

	// ListPropertyValues covering null, true, false, integer, real, text, list, map
	if entries, err := uncached.ListPropertyValues(t.Context(), unknownVault, "count"); err != nil || len(entries) != 0 {
		t.Fatalf("ListPropertyValues(unknown) = %v, %v", entries, err)
	}
	wantKinds := map[string]searchquery.PropertyKind{
		"empty":  searchquery.PropertyNull,
		"active": searchquery.PropertyBool,
		"draft":  searchquery.PropertyBool,
		"count":  searchquery.PropertyInt,
		"ratio":  searchquery.PropertyDouble,
		"author": searchquery.PropertyString,
		"tags":   searchquery.PropertyList,
		"nested": searchquery.PropertyMap,
	}
	for key, wantKind := range wantKinds {
		entries, err := uncached.ListPropertyValues(t.Context(), vaultOne, key)
		if err != nil || len(entries) != 1 || entries[0].Value.Kind != wantKind {
			t.Errorf("ListPropertyValues(%s) = %+v, %v (want kind %v)", key, entries, err, wantKind)
		}
	}

	// FindHeadings (unknown, blank -> all, phrase -> filtered)
	if h, err := uncached.FindHeadings(t.Context(), unknownVault, "alpha"); err != nil || len(h) != 0 {
		t.Fatalf("FindHeadings(unknown) = %v, %v", h, err)
	}
	allHeadings, err := uncached.FindHeadings(t.Context(), vaultOne, "   ")
	if err != nil || len(allHeadings) != 3 {
		t.Fatalf("FindHeadings(all) = %+v, %v", allHeadings, err)
	}
	matchedHeadings, err := uncached.FindHeadings(t.Context(), vaultOne, "Quick Setup")
	if err != nil || len(matchedHeadings) != 1 || matchedHeadings[0].Path != "alpha.md" {
		t.Fatalf("FindHeadings(phrase) = %+v, %v", matchedHeadings, err)
	}

	// CountUnreadableFrontmatter
	if n, err := uncached.CountUnreadableFrontmatter(t.Context(), unknownVault); err != nil || n != 0 {
		t.Fatalf("CountUnreadableFrontmatter(unknown) = %d, %v", n, err)
	}
	if n, err := uncached.CountUnreadableFrontmatter(t.Context(), vaultOne); err != nil || n != 1 {
		t.Fatalf("CountUnreadableFrontmatter = %d, %v", n, err)
	}

	// ListLinksOf & ListBacklinksOf: both uncached (SQL batch path) and cached (loadVaultGraph path)
	for _, qr := range []*note.QueryReads{uncached, cached, cached} {
		if links, err := qr.ListLinksOf(t.Context(), vaultOne, nil); err != nil || len(links) != 0 {
			t.Fatalf("ListLinksOf(nil) = %v, %v", links, err)
		}
		links, err := qr.ListLinksOf(t.Context(), vaultOne, []string{"alpha.md", "sub/beta.md", "missing.md"})
		if err != nil || len(links["alpha.md"]) == 0 || len(links["sub/beta.md"]) == 0 {
			t.Fatalf("ListLinksOf = %+v, %v", links, err)
		}

		if bl, err := qr.ListBacklinksOf(t.Context(), vaultOne, nil); err != nil || len(bl) != 0 {
			t.Fatalf("ListBacklinksOf(nil) = %v, %v", bl, err)
		}
		bl, err := qr.ListBacklinksOf(t.Context(), vaultOne, []string{"alpha.md", "sub/beta.md", "missing.md"})
		if err != nil || len(bl["alpha.md"]) == 0 || len(bl["sub/beta.md"]) == 0 {
			t.Fatalf("ListBacklinksOf = %+v, %v", bl, err)
		}
	}

	// After loadVaultGraph populated cache, GetHeads on cached Queries exercises lazy decode from rawFrontmatter!
	cachedQ := note.NewQueries(db).WithCache(cache)
	heads, err := cachedQ.GetHeads(t.Context(), vaultOne, []string{"alpha.md", "missing.md"})
	if err != nil || heads["alpha.md"].Type != "article" || heads["alpha.md"].Values["count"] != 42 {
		t.Fatalf("cached GetHeads after graph load = %+v, %v", heads, err)
	}
	// Second call hits decoded heads cache directly.
	heads2, err := cachedQ.GetHeads(t.Context(), vaultOne, []string{"alpha.md", "missing.md"})
	if err != nil || heads2["alpha.md"].Type != "article" {
		t.Fatalf("cached GetHeads second call = %+v, %v", heads2, err)
	}

	// GetNoteCandidates, ListFilePaths, ListLinksByName
	if cands, err := uncached.GetNoteCandidates(t.Context(), vaultOne, domain.Address{Scheme: domain.SchemeNote, Value: "note-alpha"}); err != nil || !slices.Equal(cands, []string{"alpha.md"}) {
		t.Fatalf("GetNoteCandidates(note) = %v, %v", cands, err)
	}
	if cands, err := uncached.GetNoteCandidates(t.Context(), vaultOne, domain.Address{Scheme: domain.SchemeName, Value: "dup"}); err != nil || len(cands) != 2 {
		t.Fatalf("GetNoteCandidates(name) = %v, %v", cands, err)
	}
	if cands, err := uncached.GetNoteCandidates(t.Context(), vaultOne, domain.Address{Scheme: "https", Value: "example.com"}); err != nil || len(cands) != 0 {
		t.Fatalf("GetNoteCandidates(https) = %v, %v", cands, err)
	}
	// Insert a non-note source so ListFilePaths returns it.
	if _, err := db.ExecContext(t.Context(),
		`INSERT INTO sources (vault_id, path, kind, size, modified_at) SELECT id, 'attachments/pic.png', 'file', 10, 0 FROM vaults WHERE identifier = ?`,
		string(vaultOne),
	); err != nil {
		t.Fatal(err)
	}
	if paths, err := uncached.ListFilePaths(t.Context(), vaultOne); err != nil || !slices.Equal(paths, []string{"attachments/pic.png"}) {
		t.Fatalf("ListFilePaths = %v, %v", paths, err)
	}
	if links, err := uncached.ListLinksByName(t.Context(), vaultOne, "beta"); err != nil || len(links) == 0 {
		t.Fatalf("ListLinksByName = %+v, %v", links, err)
	}
}

func TestProblemsAndTabKinds(t *testing.T) {
	db := openNoteDB(t)
	seedVault(t, note.NewRepository(db))

	problems := note.NewProblems(db)

	if p, err := problems.ListParseProblems(t.Context(), unknownVault); err != nil || len(p) != 0 {
		t.Fatalf("ListParseProblems(unknown) = %v, %v", p, err)
	}
	if p, err := problems.ListParseProblems(t.Context(), vaultOne); err != nil || len(p) != 1 || p[0].Path != "alpha.md" {
		t.Fatalf("ListParseProblems = %+v, %v", p, err)
	}

	if u, err := problems.GetUnreadable(t.Context(), vaultOne); err != nil || len(u) != 1 || u[0].Path != "broken.md" {
		t.Fatalf("GetUnreadable = %+v, %v", u, err)
	}

	if d, err := problems.GetDanglingLinks(t.Context(), unknownVault); err != nil || len(d) != 0 {
		t.Fatalf("GetDanglingLinks(unknown) = %v, %v", d, err)
	}
	if d, err := problems.GetDanglingLinks(t.Context(), vaultOne); err != nil || len(d) == 0 {
		t.Fatalf("GetDanglingLinks = %+v, %v", d, err)
	}

	if a, err := problems.GetAmbiguousLinks(t.Context(), unknownVault); err != nil || len(a) != 0 {
		t.Fatalf("GetAmbiguousLinks(unknown) = %v, %v", a, err)
	}
	ambig, err := problems.GetAmbiguousLinks(t.Context(), vaultOne)
	if err != nil || len(ambig) != 1 || ambig[0].Target.Value != "dup" || len(ambig[0].Candidates) != 2 {
		t.Fatalf("GetAmbiguousLinks = %+v, %v", ambig, err)
	}

	// TabKinds
	choice := plugin.NewTabKindChoice(
		func() []plugin.TabKindEntry {
			return []plugin.TabKindEntry{
				{PluginID: "p", TabKind: manifest.TabKind{Kind: "article-view", When: "target.noteType == 'article'", Rank: domain.RankDefault}},
			}
		},
		func(string) domain.ContentType { return "" },
		nil,
	)
	if kinds, err := note.NewTabKinds(nil, choice).ListTabKinds(t.Context(), domain.Vault{ID: vaultOne}, []string{"alpha.md"}); err != nil || len(kinds) != 0 {
		t.Fatalf("TabKinds(nil heads) = %v, %v", kinds, err)
	}
	tk := note.NewTabKinds(note.NewQueries(db), choice)
	if kinds, err := tk.ListTabKinds(t.Context(), domain.Vault{ID: vaultOne}, nil); err != nil || len(kinds) != 0 {
		t.Fatalf("TabKinds(nil paths) = %v, %v", kinds, err)
	}
	kinds, err := tk.ListTabKinds(t.Context(), domain.Vault{ID: vaultOne}, []string{"alpha.md", "a/dup.md"})
	if err != nil || kinds["alpha.md"] != "article-view" {
		t.Fatalf("TabKinds = %+v, %v", kinds, err)
	}

	boom := errors.New("boom")
	if _, err := note.NewTabKinds(failingHeads{err: boom}, choice).ListTabKinds(t.Context(), domain.Vault{ID: vaultOne}, []string{"alpha.md"}); !errors.Is(err, boom) {
		t.Fatalf("TabKinds error = %v, want boom", err)
	}
}

type failingHeads struct{ err error }

func (f failingHeads) GetHeads(context.Context, domain.VaultID, []string) (map[string]frontmatter.Head, error) {
	return nil, f.err
}
