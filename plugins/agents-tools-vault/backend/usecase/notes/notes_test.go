package notes_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/agents-tools-vault/backend/usecase/notes"
)

type stubFileReader struct {
	statFn func(ctx context.Context, path string) (domain.FileStat, error)
	readFn func(ctx context.Context, path string) ([]byte, domain.FileStat, error)
}

func (s *stubFileReader) StatFile(ctx context.Context, path string) (domain.FileStat, error) {
	if s.statFn != nil {
		return s.statFn(ctx, path)
	}
	return domain.FileStat{}, nil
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
	writeFn  func(ctx context.Context, path string, content []byte, baseline domain.FileStat) (domain.FileStat, error)
	createFn func(ctx context.Context, path string, content []byte) error
}

func (s *stubFileWriter) Write(ctx context.Context, path string, content []byte, baseline domain.FileStat) (domain.FileStat, error) {
	if s.writeFn != nil {
		return s.writeFn(ctx, path, content, baseline)
	}
	return domain.FileStat{}, nil
}

func (s *stubFileWriter) Create(ctx context.Context, path string, content []byte) error {
	if s.createFn != nil {
		return s.createFn(ctx, path, content)
	}
	return nil
}

type stubIndexer struct {
	scanFn func(ctx context.Context, paths []string) error
}

func (s *stubIndexer) Scan(ctx context.Context, paths []string) error {
	if s.scanFn != nil {
		return s.scanFn(ctx, paths)
	}
	return nil
}

type stubNoteLookup struct {
	getNotesFn        func(ctx context.Context, paths []string) (map[string]domain.NoteRef, error)
	listNamedPathsFn  func(ctx context.Context, name string) ([]string, error)
	listPathsOfTypeFn func(ctx context.Context, noteType domain.NoteType) ([]string, error)
}

func (s *stubNoteLookup) GetNotes(ctx context.Context, paths []string) (map[string]domain.NoteRef, error) {
	if s.getNotesFn != nil {
		return s.getNotesFn(ctx, paths)
	}
	return map[string]domain.NoteRef{}, nil
}

func (s *stubNoteLookup) ListNamedPaths(ctx context.Context, name string) ([]string, error) {
	if s.listNamedPathsFn != nil {
		return s.listNamedPathsFn(ctx, name)
	}
	return nil, nil
}

func (s *stubNoteLookup) ListPathsOfType(ctx context.Context, noteType domain.NoteType) ([]string, error) {
	if s.listPathsOfTypeFn != nil {
		return s.listPathsOfTypeFn(ctx, noteType)
	}
	return nil, nil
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

func TestReadErrorsAndSuccess(t *testing.T) {
	errRead := errors.New("disk failure")
	hash := strings.Repeat("a", 64)

	t.Run("empty path returns error", func(t *testing.T) {
		uc := notes.New(&stubFileReader{}, &stubFileWriter{}, &stubIndexer{}, &stubNoteLookup{}, &stubResolver{})
		if _, err := uc.Read(t.Context(), "   "); err == nil {
			t.Fatal("expected error for empty path")
		}
	})

	t.Run("reader error is wrapped", func(t *testing.T) {
		reader := &stubFileReader{
			readFn: func(_ context.Context, _ string) ([]byte, domain.FileStat, error) {
				return nil, domain.FileStat{}, errRead
			},
		}
		uc := notes.New(reader, &stubFileWriter{}, &stubIndexer{}, &stubNoteLookup{}, &stubResolver{})
		_, err := uc.Read(t.Context(), "notes/a.md")
		if !errors.Is(err, errRead) {
			t.Fatalf("got error %v, want wrapped %v", err, errRead)
		}
	})

	t.Run("valid note returns parsed fields", func(t *testing.T) {
		reader := &stubFileReader{
			readFn: func(_ context.Context, path string) ([]byte, domain.FileStat, error) {
				return []byte("# Hello\nBody text"), domain.FileStat{Path: path, Hash: hash}, nil
			},
		}
		resolver := &stubResolver{
			resolveFn: func(_ context.Context, _ string) string { return "notes/hello.md" },
		}
		uc := notes.New(reader, &stubFileWriter{}, &stubIndexer{}, &stubNoteLookup{}, resolver)
		got, err := uc.Read(t.Context(), "hello")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if got.Path != "notes/hello.md" || got.Fingerprint != hash || got.Title != "hello" {
			t.Fatalf("unexpected note: %+v", got)
		}
	})
}

func TestWriteValidationAndErrors(t *testing.T) {
	body := "hello"
	validToken := strings.Repeat("a", 64)
	resultHash := strings.Repeat("b", 64)
	errDisk := errors.New("disk error")
	errIndex := errors.New("index error")
	errCreate := errors.New("create error")
	errStat := errors.New("stat error")

	t.Run("empty path returns error", func(t *testing.T) {
		uc := notes.New(&stubFileReader{}, &stubFileWriter{}, &stubIndexer{}, &stubNoteLookup{}, &stubResolver{})
		if _, err := uc.Write(t.Context(), "  ", &body, ""); err == nil {
			t.Fatal("expected error for empty path")
		}
	})

	t.Run("nil text returns error", func(t *testing.T) {
		uc := notes.New(&stubFileReader{}, &stubFileWriter{}, &stubIndexer{}, &stubNoteLookup{}, &stubResolver{})
		if _, err := uc.Write(t.Context(), "notes/a.md", nil, ""); err == nil {
			t.Fatal("expected error for nil text")
		}
	})

	t.Run("appends markdown extension when missing", func(t *testing.T) {
		var savedPath string
		var scannedPaths []string
		writer := &stubFileWriter{
			writeFn: func(_ context.Context, path string, _ []byte, baseline domain.FileStat) (domain.FileStat, error) {
				savedPath = path
				if baseline.Size != 0 {
					t.Fatalf("baseline.Size = %d, want 0", baseline.Size)
				}
				return domain.FileStat{Path: path, Hash: resultHash}, nil
			},
		}
		indexer := &stubIndexer{
			scanFn: func(_ context.Context, paths []string) error {
				scannedPaths = paths
				return nil
			},
		}
		uc := notes.New(&stubFileReader{}, writer, indexer, &stubNoteLookup{}, &stubResolver{})
		got, err := uc.Write(t.Context(), "notes/plain", &body, "")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if savedPath != "notes/plain.md" || got.Path != "notes/plain.md" {
			t.Fatalf("savedPath=%q got.Path=%q, want notes/plain.md", savedPath, got.Path)
		}
		if got.Fingerprint != resultHash || got.Bytes != len(body) {
			t.Fatalf("unexpected result: %+v", got)
		}
		if len(scannedPaths) != 1 || scannedPaths[0] != "notes/plain.md" {
			t.Fatalf("scannedPaths=%v, want [notes/plain.md]", scannedPaths)
		}
	})

	t.Run("index scan failure returns wrapped error", func(t *testing.T) {
		indexer := &stubIndexer{
			scanFn: func(_ context.Context, _ []string) error { return errIndex },
		}
		uc := notes.New(&stubFileReader{}, &stubFileWriter{}, indexer, &stubNoteLookup{}, &stubResolver{})
		_, err := uc.Write(t.Context(), "notes/a.md", &body, "")
		if !errors.Is(err, errIndex) {
			t.Fatalf("got error %v, want wrapped %v", err, errIndex)
		}
	})

	t.Run("invalid fingerprint token returns error", func(t *testing.T) {
		writeCalled := false
		writer := &stubFileWriter{
			writeFn: func(_ context.Context, _ string, _ []byte, _ domain.FileStat) (domain.FileStat, error) {
				writeCalled = true
				return domain.FileStat{}, nil
			},
		}
		uc := notes.New(&stubFileReader{}, writer, &stubIndexer{}, &stubNoteLookup{}, &stubResolver{})
		if _, err := uc.Write(t.Context(), "notes/a.md", &body, "not-a-hash"); err == nil {
			t.Fatal("expected error for invalid fingerprint")
		}
		if writeCalled {
			t.Fatal("writer.Write must not be called for invalid fingerprint")
		}
	})

	t.Run("write with token wraps stale error", func(t *testing.T) {
		writer := &stubFileWriter{
			writeFn: func(_ context.Context, _ string, _ []byte, baseline domain.FileStat) (domain.FileStat, error) {
				if baseline.Hash != validToken {
					t.Fatalf("baseline.Hash = %q, want %q", baseline.Hash, validToken)
				}
				return domain.FileStat{}, host.ErrStale
			},
		}
		uc := notes.New(&stubFileReader{}, writer, &stubIndexer{}, &stubNoteLookup{}, &stubResolver{})
		_, err := uc.Write(t.Context(), "notes/a.md", &body, validToken)
		if !errors.Is(err, host.ErrStale) {
			t.Fatalf("got error %v, want wrapped host.ErrStale", err)
		}
		if !strings.Contains(err.Error(), "changed since") {
			t.Fatalf("expected stale guidance in error, got %q", err.Error())
		}
	})

	t.Run("write with token wraps generic write error", func(t *testing.T) {
		writer := &stubFileWriter{
			writeFn: func(_ context.Context, _ string, _ []byte, _ domain.FileStat) (domain.FileStat, error) {
				return domain.FileStat{}, errDisk
			},
		}
		uc := notes.New(&stubFileReader{}, writer, &stubIndexer{}, &stubNoteLookup{}, &stubResolver{})
		_, err := uc.Write(t.Context(), "notes/a.md", &body, validToken)
		if !errors.Is(err, errDisk) {
			t.Fatalf("got error %v, want wrapped %v", err, errDisk)
		}
	})

	t.Run("write with token returns updated fingerprint", func(t *testing.T) {
		writer := &stubFileWriter{
			writeFn: func(_ context.Context, path string, _ []byte, _ domain.FileStat) (domain.FileStat, error) {
				return domain.FileStat{Path: path, Hash: resultHash}, nil
			},
		}
		uc := notes.New(&stubFileReader{}, writer, &stubIndexer{}, &stubNoteLookup{}, &stubResolver{})
		got, err := uc.Write(t.Context(), "notes/a.md", &body, validToken)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if got.Fingerprint != resultHash {
			t.Fatalf("Fingerprint = %q, want %q", got.Fingerprint, resultHash)
		}
	})

	t.Run("write without token does not create on non-ErrNotExist error", func(t *testing.T) {
		createCalled := false
		writer := &stubFileWriter{
			writeFn: func(_ context.Context, _ string, _ []byte, _ domain.FileStat) (domain.FileStat, error) {
				return domain.FileStat{}, errDisk
			},
			createFn: func(_ context.Context, _ string, _ []byte) error {
				createCalled = true
				return nil
			},
		}
		uc := notes.New(&stubFileReader{}, writer, &stubIndexer{}, &stubNoteLookup{}, &stubResolver{})
		_, err := uc.Write(t.Context(), "notes/a.md", &body, "")
		if !errors.Is(err, errDisk) {
			t.Fatalf("got error %v, want wrapped %v", err, errDisk)
		}
		if createCalled {
			t.Fatal("Create must not be called when Write returns non-ErrNotExist error")
		}
	})

	t.Run("write without token returns error when Create fails", func(t *testing.T) {
		writer := &stubFileWriter{
			writeFn: func(_ context.Context, _ string, _ []byte, _ domain.FileStat) (domain.FileStat, error) {
				return domain.FileStat{}, host.ErrNotExist
			},
			createFn: func(_ context.Context, _ string, _ []byte) error {
				return errCreate
			},
		}
		uc := notes.New(&stubFileReader{}, writer, &stubIndexer{}, &stubNoteLookup{}, &stubResolver{})
		_, err := uc.Write(t.Context(), "notes/a.md", &body, "")
		if !errors.Is(err, errCreate) {
			t.Fatalf("got error %v, want wrapped %v", err, errCreate)
		}
	})

	t.Run("write without token returns error when StatFile after Create fails", func(t *testing.T) {
		writer := &stubFileWriter{
			writeFn: func(_ context.Context, _ string, _ []byte, _ domain.FileStat) (domain.FileStat, error) {
				return domain.FileStat{}, host.ErrNotExist
			},
			createFn: func(_ context.Context, _ string, _ []byte) error { return nil },
		}
		reader := &stubFileReader{
			statFn: func(_ context.Context, _ string) (domain.FileStat, error) {
				return domain.FileStat{}, errStat
			},
		}
		uc := notes.New(reader, writer, &stubIndexer{}, &stubNoteLookup{}, &stubResolver{})
		_, err := uc.Write(t.Context(), "notes/a.md", &body, "")
		if !errors.Is(err, errStat) {
			t.Fatalf("got error %v, want wrapped %v", err, errStat)
		}
	})

	t.Run("write without token creates and returns stat fingerprint", func(t *testing.T) {
		writer := &stubFileWriter{
			writeFn: func(_ context.Context, _ string, _ []byte, _ domain.FileStat) (domain.FileStat, error) {
				return domain.FileStat{}, host.ErrNotExist
			},
			createFn: func(_ context.Context, _ string, _ []byte) error { return nil },
		}
		reader := &stubFileReader{
			statFn: func(_ context.Context, path string) (domain.FileStat, error) {
				return domain.FileStat{Path: path, Hash: resultHash}, nil
			},
		}
		uc := notes.New(reader, writer, &stubIndexer{}, &stubNoteLookup{}, &stubResolver{})
		got, err := uc.Write(t.Context(), "notes/new.md", &body, "")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if got.Fingerprint != resultHash {
			t.Fatalf("Fingerprint = %q, want %q", got.Fingerprint, resultHash)
		}
	})
}

func TestListHeadings(t *testing.T) {
	errRead := errors.New("read failed")

	t.Run("empty path returns error", func(t *testing.T) {
		uc := notes.New(&stubFileReader{}, &stubFileWriter{}, &stubIndexer{}, &stubNoteLookup{}, &stubResolver{})
		if _, _, err := uc.ListHeadings(t.Context(), "   "); err == nil {
			t.Fatal("expected error for empty path")
		}
	})

	t.Run("reader error is wrapped", func(t *testing.T) {
		reader := &stubFileReader{
			readFn: func(_ context.Context, _ string) ([]byte, domain.FileStat, error) {
				return nil, domain.FileStat{}, errRead
			},
		}
		uc := notes.New(reader, &stubFileWriter{}, &stubIndexer{}, &stubNoteLookup{}, &stubResolver{})
		_, _, err := uc.ListHeadings(t.Context(), "notes/doc.md")
		if !errors.Is(err, errRead) {
			t.Fatalf("got error %v, want wrapped %v", err, errRead)
		}
	})

	t.Run("returns resolved path and headings", func(t *testing.T) {
		reader := &stubFileReader{
			readFn: func(_ context.Context, path string) ([]byte, domain.FileStat, error) {
				return []byte("# Top\n\n## Sub\ntext"), domain.FileStat{Path: path}, nil
			},
		}
		resolver := &stubResolver{
			resolveFn: func(_ context.Context, _ string) string { return "notes/doc.md" },
		}
		uc := notes.New(reader, &stubFileWriter{}, &stubIndexer{}, &stubNoteLookup{}, resolver)
		path, headings, err := uc.ListHeadings(t.Context(), "doc")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if path != "notes/doc.md" {
			t.Fatalf("path = %q, want notes/doc.md", path)
		}
		if len(headings) != 2 || headings[0].Text != "Top" || headings[1].Text != "Sub" {
			t.Fatalf("unexpected headings: %+v", headings)
		}
	})
}

func TestSearchErrorsAndRanking(t *testing.T) {
	errList := errors.New("list failed")
	errRefs := errors.New("refs failed")
	errRead := errors.New("read failed")

	t.Run("empty query returns empty slice without lookup", func(t *testing.T) {
		called := false
		lookup := &stubNoteLookup{
			listPathsOfTypeFn: func(_ context.Context, _ domain.NoteType) ([]string, error) {
				called = true
				return nil, nil
			},
		}
		uc := notes.New(&stubFileReader{}, &stubFileWriter{}, &stubIndexer{}, lookup, &stubResolver{})
		matches, total, err := uc.Search(t.Context(), "   ", 10)
		if err != nil || total != 0 || len(matches) != 0 {
			t.Fatalf("Search = (%v, %d, %v), want ([], 0, nil)", matches, total, err)
		}
		if called {
			t.Fatal("lookup must not be called for empty query")
		}
	})

	t.Run("list paths error propagates", func(t *testing.T) {
		lookup := &stubNoteLookup{
			listPathsOfTypeFn: func(_ context.Context, _ domain.NoteType) ([]string, error) {
				return nil, errList
			},
		}
		uc := notes.New(&stubFileReader{}, &stubFileWriter{}, &stubIndexer{}, lookup, &stubResolver{})
		_, _, err := uc.Search(t.Context(), "alpha", 10)
		if !errors.Is(err, errList) {
			t.Fatalf("got error %v, want %v", err, errList)
		}
	})

	t.Run("list paths falls back when typed query fails with non-empty slice", func(t *testing.T) {
		fallbackCalled := false
		lookup := &stubNoteLookup{
			listPathsOfTypeFn: func(_ context.Context, noteType domain.NoteType) ([]string, error) {
				if noteType == domain.TypeNote {
					return []string{"notes/ignored.md"}, errList
				}
				fallbackCalled = true
				return []string{"notes/alpha.md"}, nil
			},
		}
		uc := notes.New(&stubFileReader{}, &stubFileWriter{}, &stubIndexer{}, lookup, &stubResolver{})
		matches, total, err := uc.Search(t.Context(), "alpha", 10)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !fallbackCalled || total != 1 || len(matches) != 1 || matches[0].Path != "notes/alpha.md" {
			t.Fatalf("fallback=%v matches=%+v total=%d", fallbackCalled, matches, total)
		}
	})

	t.Run("list paths does not fall back when typed query succeeds", func(t *testing.T) {
		lookup := &stubNoteLookup{
			listPathsOfTypeFn: func(_ context.Context, noteType domain.NoteType) ([]string, error) {
				if noteType == domain.TypeNote {
					return []string{"notes/alpha.md"}, nil
				}
				return nil, errList
			},
		}
		uc := notes.New(&stubFileReader{}, &stubFileWriter{}, &stubIndexer{}, lookup, &stubResolver{})
		matches, total, err := uc.Search(t.Context(), "alpha", 10)
		if err != nil || total != 1 || len(matches) != 1 {
			t.Fatalf("Search = (%+v, %d, %v), want 1 match", matches, total, err)
		}
	})

	t.Run("get notes error propagates", func(t *testing.T) {
		lookup := &stubNoteLookup{
			listPathsOfTypeFn: func(_ context.Context, _ domain.NoteType) ([]string, error) {
				return []string{"notes/a.md"}, nil
			},
			getNotesFn: func(_ context.Context, _ []string) (map[string]domain.NoteRef, error) {
				return nil, errRefs
			},
		}
		uc := notes.New(&stubFileReader{}, &stubFileWriter{}, &stubIndexer{}, lookup, &stubResolver{})
		_, _, err := uc.Search(t.Context(), "alpha", 10)
		if !errors.Is(err, errRefs) {
			t.Fatalf("got error %v, want %v", err, errRefs)
		}
	})

	t.Run("canceled context stops scoring", func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		lookup := &stubNoteLookup{
			listPathsOfTypeFn: func(_ context.Context, _ domain.NoteType) ([]string, error) {
				return []string{"notes/alpha.md"}, nil
			},
		}
		uc := notes.New(&stubFileReader{}, &stubFileWriter{}, &stubIndexer{}, lookup, &stubResolver{})
		_, _, err := uc.Search(ctx, "alpha", 10)
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("got error %v, want context.Canceled", err)
		}
	})

	t.Run("sorts by score then path, respects limit, handles title fallback and read errors", func(t *testing.T) {
		lookup := &stubNoteLookup{
			listPathsOfTypeFn: func(_ context.Context, _ domain.NoteType) ([]string, error) {
				return []string{
					"notes/z-unreadable.md",
					"notes/b-tie.md",
					"notes/a-tie.md",
					"notes/high.md",
					"notes/miss.md",
				}, nil
			},
			getNotesFn: func(_ context.Context, _ []string) (map[string]domain.NoteRef, error) {
				return map[string]domain.NoteRef{
					"notes/high.md":  {Title: "alpha"},
					"notes/b-tie.md": {Title: ""},
				}, nil
			},
		}
		reader := &stubFileReader{
			readFn: func(_ context.Context, path string) ([]byte, domain.FileStat, error) {
				switch path {
				case "notes/z-unreadable.md":
					return []byte("alpha"), domain.FileStat{Path: path}, errRead
				case "notes/b-tie.md", "notes/a-tie.md":
					return []byte("body alpha"), domain.FileStat{Path: path}, nil
				case "notes/high.md":
					return []byte("body alpha"), domain.FileStat{Path: path}, nil
				default:
					return []byte("unrelated"), domain.FileStat{Path: path}, nil
				}
			},
		}
		uc := notes.New(reader, &stubFileWriter{}, &stubIndexer{}, lookup, &stubResolver{})

		matches, total, err := uc.Search(t.Context(), "alpha", 3)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if total != 3 || len(matches) != 3 {
			t.Fatalf("total=%d len=%d, want 3, 3 (matches=%+v)", total, len(matches), matches)
		}
		if matches[0].Path != "notes/high.md" || matches[0].Title != "alpha" {
			t.Fatalf("first match = %+v, want notes/high.md with title alpha", matches[0])
		}
		if matches[1].Path != "notes/a-tie.md" || matches[1].Title != "a-tie" {
			t.Fatalf("second match = %+v, want notes/a-tie.md with basename title", matches[1])
		}
		if matches[2].Path != "notes/b-tie.md" || matches[2].Title != "b-tie" {
			t.Fatalf("third match = %+v, want notes/b-tie.md with basename title", matches[2])
		}

		limited, limitedTotal, err := uc.Search(t.Context(), "alpha", 2)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if limitedTotal != 3 || len(limited) != 2 {
			t.Fatalf("limited total=%d len=%d, want 3, 2", limitedTotal, len(limited))
		}
	})
}
