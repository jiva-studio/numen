package noteswire_test

import (
	"context"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/agents-tools-vault/backend/api"
	"github.com/jiva-studio/numen/plugins/agents-tools-vault/backend/usecase/notes"
	"github.com/jiva-studio/numen/plugins/agents-tools-vault/backend/wire/noteswire"
)

type stubFileReader struct {
	readFn func(ctx context.Context, path string) ([]byte, domain.FileStat, error)
}

func (s *stubFileReader) StatFile(_ context.Context, path string) (domain.FileStat, error) {
	return domain.FileStat{Path: path}, nil
}

func (s *stubFileReader) Read(ctx context.Context, path string) ([]byte, domain.FileStat, error) {
	if s.readFn != nil {
		return s.readFn(ctx, path)
	}
	return nil, domain.FileStat{}, nil
}

func (s *stubFileReader) ReadRange(_ context.Context, _ string, _, _ int) (host.FileRange, error) {
	return host.FileRange{}, nil
}

type stubFileWriter struct {
	hash string
}

func (s *stubFileWriter) Write(_ context.Context, path string, _ []byte, _ domain.FileStat) (domain.FileStat, error) {
	return domain.FileStat{Path: path, Hash: s.hash}, nil
}

func (s *stubFileWriter) Create(_ context.Context, _ string, _ []byte) error { return nil }

type stubIndexer struct{}

func (s *stubIndexer) Scan(_ context.Context, _ []string) error { return nil }

type stubNoteLookup struct{}

func (s *stubNoteLookup) GetNotes(_ context.Context, _ []string) (map[string]domain.NoteRef, error) {
	return map[string]domain.NoteRef{
		"notes/alpha.md": {Title: "Alpha", ID: "n1"},
	}, nil
}

func (s *stubNoteLookup) ListNamedPaths(_ context.Context, _ string) ([]string, error) {
	return []string{"notes/alpha.md"}, nil
}

func (s *stubNoteLookup) ListPathsOfType(_ context.Context, _ domain.NoteType) ([]string, error) {
	return []string{"notes/alpha.md"}, nil
}

type stubResolver struct{}

func (s *stubResolver) Resolve(_ context.Context, name string) string { return name }

func TestNotesWireHandlers(t *testing.T) {
	hash := strings.Repeat("a", 64)
	reader := &stubFileReader{
		readFn: func(_ context.Context, path string) ([]byte, domain.FileStat, error) {
			return []byte("# Top\n\nAlpha body"), domain.FileStat{Path: path, Hash: hash}, nil
		},
	}
	uc := notes.New(reader, &stubFileWriter{hash: hash}, &stubIndexer{}, &stubResolver{})
	finder := notes.NewFinder(reader, &stubNoteLookup{})

	if _, err := noteswire.ReadNote(t.Context(), uc, api.NoteReadInput{}); err == nil {
		t.Fatal("expected ReadNote error for empty path")
	}
	readOut, err := noteswire.ReadNote(t.Context(), uc, api.NoteReadInput{Path: "notes/alpha.md"})
	if err != nil || readOut.Fingerprint != hash {
		t.Fatalf("ReadNote = (%+v, %v)", readOut, err)
	}

	if _, err := noteswire.WriteNote(t.Context(), uc, api.NoteWriteInput{}); err == nil {
		t.Fatal("expected WriteNote error for empty path")
	}
	text := "hello"
	writeOut, err := noteswire.WriteNote(t.Context(), uc, api.NoteWriteInput{Path: "notes/alpha.md", Text: &text})
	if err != nil || writeOut.Bytes != len("hello\n") || writeOut.Fingerprint != hash {
		t.Fatalf("WriteNote = (%+v, %v)", writeOut, err)
	}

	if _, err := noteswire.EditNote(t.Context(), uc, api.NoteEditInput{Path: "notes/alpha.md", OldText: "Alpha"}); err == nil {
		t.Fatal("expected EditNote error for a missing fingerprint")
	}
	editOut, err := noteswire.EditNote(t.Context(), uc, api.NoteEditInput{
		Path: "notes/alpha.md", OldText: "Alpha", NewText: "Beta", Fingerprint: hash,
	})
	if err != nil || editOut.Bytes != len("# Top\n\nBeta body") || editOut.Fingerprint != hash {
		t.Fatalf("EditNote = (%+v, %v)", editOut, err)
	}

	if _, err := noteswire.ListHeadings(t.Context(), uc, api.NoteHeadingListInput{}); err == nil {
		t.Fatal("expected ListHeadings error for empty path")
	}
	headingsOut, err := noteswire.ListHeadings(t.Context(), uc, api.NoteHeadingListInput{Path: "notes/alpha.md"})
	if err != nil || len(headingsOut.Headings) != 1 || headingsOut.Headings[0].Text != "Top" {
		t.Fatalf("ListHeadings = (%+v, %v)", headingsOut, err)
	}

	canceled, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := noteswire.SearchNotes(canceled, finder, api.NoteSearchInput{Query: "alpha"}); err == nil {
		t.Fatal("expected SearchNotes error for canceled context")
	}
	searchOut, err := noteswire.SearchNotes(t.Context(), finder, api.NoteSearchInput{Query: "alpha", Limit: 5})
	if err != nil || searchOut.Total != 1 || len(searchOut.Matches) != 1 {
		t.Fatalf("SearchNotes = (%+v, %v)", searchOut, err)
	}

	if _, err := noteswire.ListNotes(t.Context(), finder, api.NoteListInput{Limit: -1}); err == nil {
		t.Fatal("expected ListNotes error for negative limit")
	}
	listOut, err := noteswire.ListNotes(t.Context(), finder, api.NoteListInput{})
	if err != nil || listOut.Total != 1 || len(listOut.Notes) != 1 {
		t.Fatalf("ListNotes = (%+v, %v)", listOut, err)
	}

	if _, err := noteswire.ListTitles(t.Context(), finder, api.NoteTitleListInput{Paths: make([]string, 51)}); err == nil {
		t.Fatal("expected ListTitles error for oversized batch")
	}
	titlesOut, err := noteswire.ListTitles(t.Context(), finder, api.NoteTitleListInput{Paths: []string{"notes/alpha.md", "notes/missing.md"}})
	if err != nil || len(titlesOut.Notes) != 1 || len(titlesOut.MissingPaths) != 1 {
		t.Fatalf("ListTitles = (%+v, %v)", titlesOut, err)
	}

	if _, err := noteswire.ResolveName(t.Context(), finder, api.NoteResolveInput{}); err == nil {
		t.Fatal("expected ResolveName error for empty name")
	}
	resolveOut, err := noteswire.ResolveName(t.Context(), finder, api.NoteResolveInput{Name: "alpha"})
	if err != nil || len(resolveOut.Paths) != 1 {
		t.Fatalf("ResolveName = (%+v, %v)", resolveOut, err)
	}
}
