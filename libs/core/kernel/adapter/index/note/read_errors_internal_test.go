package note

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"testing"

	_ "modernc.org/sqlite"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/frontmatter"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/searchquery"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

func openReadFixture(t *testing.T, schema string) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	testsupport.CloseAfter(t, db)
	if _, err := db.ExecContext(t.Context(), schema); err != nil {
		t.Fatal(err)
	}
	return db
}

func TestReadsReturnErrorsBeforeAndAfterVaultLookup(t *testing.T) {
	t.Parallel()
	db := openReadFixture(t, `CREATE TABLE vaults (id INTEGER, identifier TEXT);
		INSERT INTO vaults VALUES (1, 'v1')`)
	canceled, cancel := context.WithCancel(t.Context())
	cancel()
	for _, ctx := range []context.Context{canceled, t.Context()} {
		queries := NewQueries(db)
		reads := NewQueryReads(db)
		problems := NewProblems(db)
		paths := []string{"a.md"}
		check := func(operation string, err error) {
			t.Helper()
			if err == nil || ctx.Err() != nil && !errors.Is(err, context.Canceled) {
				t.Errorf("%s returned %v with context error %v", operation, err, ctx.Err())
			}
		}
		_, err := queries.GetSummary(ctx, "v1")
		check("GetSummary", err)
		_, err = queries.ListNamedPaths(ctx, "v1", "a")
		check("ListNamedPaths", err)
		_, err = queries.GetNameMatches(ctx, "v1", "a", 1)
		check("GetNameMatches", err)
		_, err = queries.GetHeads(ctx, "v1", paths)
		check("GetHeads", err)
		_, err = queries.GetHeadings(ctx, "v1", paths)
		check("GetHeadings", err)
		_, err = queries.GetTypes(ctx, "v1", paths)
		check("GetTypes", err)
		_, err = queries.ListPathsOfType(ctx, "v1", domain.TypeNote)
		check("ListPathsOfType", err)
		_, _, err = queries.GetOpeningNote(ctx, "v1")
		check("GetOpeningNote", err)
		_, err = queries.ListLinks(ctx, "v1", "a.md")
		check("ListLinks", err)
		_, err = queries.ListBacklinks(ctx, "v1", "a.md")
		check("ListBacklinks", err)
		_, err = queries.ResolveLinks(ctx, "v1", "a.md", []string{"a"})
		check("ResolveLinks", err)
		_, err = reads.ListFrontmatter(ctx, "v1", frontmatter.Query{Limit: 1})
		check("ListFrontmatter by cursor", err)
		_, err = reads.ListFrontmatter(ctx, "v1", frontmatter.Query{Limit: 1, Paths: paths})
		check("ListFrontmatter by path", err)
		_, err = reads.ListPropertyValues(ctx, "v1", "key")
		check("ListPropertyValues", err)
		_, err = reads.FindHeadings(ctx, "v1", "")
		check("FindHeadings", err)
		_, err = reads.CountUnreadableFrontmatter(ctx, "v1")
		check("CountUnreadableFrontmatter", err)
		_, err = reads.ListFilePaths(ctx, "v1")
		check("ListFilePaths", err)
		_, err = reads.ListLinksByName(ctx, "v1", "a")
		check("ListLinksByName", err)
		_, err = reads.ListLinksOf(ctx, "v1", paths)
		check("ListLinksOf", err)
		_, err = reads.ListBacklinksOf(ctx, "v1", paths)
		check("ListBacklinksOf", err)
		_, err = reads.WithCache(NewCache()).ListBacklinksOf(ctx, "v1", paths)
		check("ListBacklinksOf with cache", err)
		_, err = reads.WithCache(NewCache()).ListLinksOf(ctx, "v1", paths)
		check("ListLinksOf with cache", err)
		_, err = queries.WithCache(NewCache()).GetNotes(ctx, "v1", paths)
		check("GetNotes with cache", err)
		_, err = problems.ListParseProblems(ctx, "v1")
		check("ListParseProblems", err)
		_, err = problems.GetDanglingLinks(ctx, "v1")
		check("GetDanglingLinks", err)
		_, err = problems.GetAmbiguousLinks(ctx, "v1")
		check("GetAmbiguousLinks", err)
	}
}

func TestPropertyDecodingRejectsWrongTypesAndPreservesNumbers(t *testing.T) {
	t.Parallel()
	for _, kind := range []string{"integer", "real", "array"} {
		if _, err := decodePropertyValue(kind, "invalid"); err == nil {
			t.Errorf("%s accepted a malformed value", kind)
		}
	}
	for _, test := range []struct {
		input string
		want  searchquery.PropertyValue
	}{
		{"10", searchquery.PropertyValue{Kind: searchquery.PropertyInt, Int: 10}},
		{"9223372036854775807", searchquery.PropertyValue{Kind: searchquery.PropertyInt, Int: 9223372036854775807}},
		{"1.5", searchquery.PropertyValue{Kind: searchquery.PropertyDouble, Double: 1.5}},
		{"1e400", searchquery.PropertyValue{Kind: searchquery.PropertyString, Text: "1e400"}},
	} {
		got := convertNumber(json.Number(test.input))
		if got.Kind != test.want.Kind || got.Int != test.want.Int || got.Double != test.want.Double || got.Text != test.want.Text {
			t.Errorf("number %q = %+v, want %+v", test.input, got, test.want)
		}
	}
}

func TestFrontmatterReadsReportTheInvalidNote(t *testing.T) {
	t.Parallel()
	db := openReadFixture(t, `
		CREATE TABLE vaults (id INTEGER, identifier TEXT);
		CREATE TABLE sources (id INTEGER, vault_id INTEGER, path TEXT);
		CREATE TABLE notes (source_id INTEGER, vault_id INTEGER, type TEXT, frontmatter TEXT);
		INSERT INTO vaults VALUES (1, 'v1');
		INSERT INTO sources VALUES (1, 1, 'a.md'), (2, 1, 'bad.md');
		INSERT INTO notes VALUES (1, 1, 'note', '{}'), (2, 1, 'note', '{bad')`)
	ctx := t.Context()
	paths := []string{"a.md", "bad.md"}
	reads := NewQueryReads(db)
	for _, query := range []frontmatter.Query{{Limit: 2}, {Limit: 2, Paths: paths}} {
		if notes, err := reads.ListFrontmatter(ctx, "v1", query); !errors.As(err, new(*json.SyntaxError)) || notes != nil {
			t.Errorf("frontmatter = %v, %v, want a syntax error", notes, err)
		}
	}
	if heads, err := NewQueries(db).GetHeads(ctx, "v1", paths); !errors.As(err, new(*json.SyntaxError)) || heads != nil {
		t.Errorf("heads = %v, %v, want a syntax error", heads, err)
	}
	if entries, err := reads.ListPropertyValues(ctx, "v1", "count"); err == nil || entries != nil {
		t.Errorf("property values = %v, %v, want a JSON error", entries, err)
	}
}

func TestMalformedRowsFailWithoutPartialAnswers(t *testing.T) {
	t.Parallel()
	db := openReadFixture(t, `
		CREATE TABLE vaults (id INTEGER, identifier TEXT);
		CREATE TABLE sources (id INTEGER, vault_id INTEGER, path TEXT, kind TEXT);
		CREATE TABLE notes (source_id INTEGER, vault_id INTEGER, folded_name TEXT, title TEXT, type TEXT, identifier TEXT, frontmatter TEXT);
		CREATE TABLE links (note_id INTEGER, position INTEGER, scheme TEXT, target TEXT, role TEXT, type TEXT, why TEXT, label TEXT, marker TEXT, folded_name TEXT);
		CREATE TABLE headings (note_id INTEGER, line INTEGER, level INTEGER, text TEXT);
		CREATE TABLE problems (note_id INTEGER, detail TEXT);
		INSERT INTO vaults VALUES (1, 'v1');
		INSERT INTO sources VALUES (1, 1, 'a.md', 'note'), (2, 1, 'b.md', 'note');
		INSERT INTO notes VALUES (1, 1, 'a', 'A', 'note', 'id-a', '{}'), (2, 1, 'b', NULL, NULL, 'id-b', '{');
		INSERT INTO links VALUES (1, 0, 'name', 'a', 'ref', NULL, NULL, NULL, NULL, 'a'),
			(1, 1, 'name', 'a', NULL, NULL, NULL, NULL, NULL, 'a'),
			(1, 2, 'name', 'missing', NULL, NULL, NULL, NULL, NULL, 'missing');
		INSERT INTO headings VALUES (1, 1, 1, 'first'), (1, 2, 2, NULL);
		INSERT INTO problems VALUES (1, 'first'), (1, NULL)`)
	ctx := t.Context()
	paths := []string{"a.md", "b.md"}
	queries := NewQueries(db)
	reads := NewQueryReads(db)
	problems := NewProblems(db)
	if notes, err := queries.GetNotes(ctx, "v1", paths); err == nil || notes != nil {
		t.Errorf("notes = %v, %v", notes, err)
	}
	if types, err := queries.GetTypes(ctx, "v1", paths); err == nil || types != nil {
		t.Errorf("types = %v, %v", types, err)
	}
	if heads, err := queries.GetHeads(ctx, "v1", paths); err == nil || heads != nil {
		t.Errorf("heads = %v, %v", heads, err)
	}
	if headings, err := queries.GetHeadings(ctx, "v1", paths); err == nil || headings != nil {
		t.Errorf("headings = %v, %v", headings, err)
	}
	if headings, err := reads.FindHeadings(ctx, "v1", ""); err == nil || headings != nil {
		t.Errorf("heading search = %v, %v", headings, err)
	}
	if links, err := queries.ListLinks(ctx, "v1", "a.md"); err == nil || links != nil {
		t.Errorf("links = %v, %v", links, err)
	}
	if links, err := queries.ListBacklinks(ctx, "v1", "a.md"); err == nil || links != nil {
		t.Errorf("backlinks = %v, %v", links, err)
	}
	if links, err := reads.ListLinksOf(ctx, "v1", paths); err == nil || links != nil {
		t.Errorf("batched links = %v, %v", links, err)
	}
	if links, err := reads.ListBacklinksOf(ctx, "v1", paths); err == nil || links != nil {
		t.Errorf("batched backlinks = %v, %v", links, err)
	}
	if links, err := reads.ListLinksByName(ctx, "v1", "a"); err == nil || links != nil {
		t.Errorf("links by name = %v, %v", links, err)
	}
	if links, err := problems.GetDanglingLinks(ctx, "v1"); err == nil || links != nil {
		t.Errorf("dangling links = %v, %v", links, err)
	}
	if found, err := problems.ListParseProblems(ctx, "v1"); err == nil || found != nil {
		t.Errorf("problems = %v, %v", found, err)
	}
	if _, err := loadVaultNotes(ctx, db, 1); err == nil {
		t.Error("vault notes accepted a null title")
	}
	if _, err := loadVaultLinks(ctx, db, 1); err == nil {
		t.Error("vault links accepted a null role")
	}
}
