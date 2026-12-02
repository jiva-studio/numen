package files_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/agents-tools-vault/backend/usecase/files"
)

type stubFileReader struct {
	readRangeFn func(ctx context.Context, path string, start, length int) (host.FileRange, error)
}

func (s *stubFileReader) StatFile(_ context.Context, _ string) (domain.FileStat, error) {
	return domain.FileStat{}, nil
}

func (s *stubFileReader) Read(_ context.Context, _ string) ([]byte, domain.FileStat, error) {
	return nil, domain.FileStat{}, nil
}

func (s *stubFileReader) ReadRange(ctx context.Context, path string, start, length int) (host.FileRange, error) {
	if s.readRangeFn != nil {
		return s.readRangeFn(ctx, path, start, length)
	}
	return host.FileRange{}, nil
}

type stubFileWriter struct {
	createFn func(ctx context.Context, path string, content []byte) error
}

func (s *stubFileWriter) Write(_ context.Context, _ string, _ []byte, _ domain.FileStat) (domain.FileStat, error) {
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

func TestRead(t *testing.T) {
	hash := strings.Repeat("a", 64)
	errDisk := errors.New("disk error")

	t.Run("rejects empty path", func(t *testing.T) {
		uc := files.New(&stubFileReader{}, &stubFileWriter{}, &stubIndexer{})
		if _, err := uc.Read(t.Context(), "   ", 0, 10); err == nil {
			t.Fatal("expected error for empty path")
		}
	})

	t.Run("clamps negative start and out-of-range length", func(t *testing.T) {
		cases := []struct {
			name       string
			inStart    int
			inLength   int
			wantStart  int
			wantLength int
		}{
			{name: "negative start and zero length", inStart: -5, inLength: 0, wantStart: 0, wantLength: 16000},
			{name: "above max length", inStart: 10, inLength: 20000, wantStart: 10, wantLength: 16000},
			{name: "within bounds", inStart: 4, inLength: 50, wantStart: 4, wantLength: 50},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				var gotStart, gotLength int
				reader := &stubFileReader{
					readRangeFn: func(_ context.Context, path string, start, length int) (host.FileRange, error) {
						gotStart, gotLength = start, length
						return host.FileRange{
							Text:  "hello",
							Start: start,
							Stat:  domain.FileStat{Path: path, Size: 5, Hash: hash},
						}, nil
					},
				}
				uc := files.New(reader, &stubFileWriter{}, &stubIndexer{})
				got, err := uc.Read(t.Context(), "docs/readme.txt", tc.inStart, tc.inLength)
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				if gotStart != tc.wantStart || gotLength != tc.wantLength {
					t.Fatalf("ReadRange(%d, %d), want (%d, %d)", gotStart, gotLength, tc.wantStart, tc.wantLength)
				}
				if got.Path != "docs/readme.txt" || got.Text != "hello" || got.Size != 5 || got.Fingerprint != hash {
					t.Fatalf("unexpected result: %+v", got)
				}
			})
		}
	})

	t.Run("returns guidance for non-text file", func(t *testing.T) {
		reader := &stubFileReader{
			readRangeFn: func(_ context.Context, _ string, _, _ int) (host.FileRange, error) {
				return host.FileRange{}, host.ErrNotText
			},
		}
		uc := files.New(reader, &stubFileWriter{}, &stubIndexer{})
		_, err := uc.Read(t.Context(), "books/a.pdf", 0, 100)
		if err == nil || !strings.Contains(err.Error(), "not a text file") {
			t.Fatalf("got error %v, want non-text guidance", err)
		}
	})

	t.Run("wraps generic read error", func(t *testing.T) {
		reader := &stubFileReader{
			readRangeFn: func(_ context.Context, _ string, _, _ int) (host.FileRange, error) {
				return host.FileRange{}, errDisk
			},
		}
		uc := files.New(reader, &stubFileWriter{}, &stubIndexer{})
		_, err := uc.Read(t.Context(), "docs/a.txt", 0, 100)
		if !errors.Is(err, errDisk) {
			t.Fatalf("got error %v, want wrapped %v", err, errDisk)
		}
	})
}

func TestCreate(t *testing.T) {
	errCreate := errors.New("create failed")
	errScan := errors.New("scan failed")

	t.Run("rejects empty path", func(t *testing.T) {
		uc := files.New(&stubFileReader{}, &stubFileWriter{}, &stubIndexer{})
		if _, err := uc.Create(t.Context(), " ", "data"); err == nil {
			t.Fatal("expected error for empty path")
		}
	})

	t.Run("wraps create error without scanning", func(t *testing.T) {
		scanned := false
		writer := &stubFileWriter{
			createFn: func(_ context.Context, _ string, _ []byte) error { return errCreate },
		}
		indexer := &stubIndexer{
			scanFn: func(_ context.Context, _ []string) error {
				scanned = true
				return nil
			},
		}
		uc := files.New(&stubFileReader{}, writer, indexer)
		_, err := uc.Create(t.Context(), "docs/new.txt", "data")
		if !errors.Is(err, errCreate) {
			t.Fatalf("got error %v, want wrapped %v", err, errCreate)
		}
		if scanned {
			t.Fatal("Scan must not be called when Create fails")
		}
	})

	t.Run("wraps scan error", func(t *testing.T) {
		indexer := &stubIndexer{
			scanFn: func(_ context.Context, _ []string) error { return errScan },
		}
		uc := files.New(&stubFileReader{}, &stubFileWriter{}, indexer)
		_, err := uc.Create(t.Context(), "docs/new.txt", "data")
		if !errors.Is(err, errScan) {
			t.Fatalf("got error %v, want wrapped %v", err, errScan)
		}
	})

	t.Run("creates file, scans path, and returns byte size", func(t *testing.T) {
		var written []byte
		var scanned []string
		writer := &stubFileWriter{
			createFn: func(_ context.Context, _ string, content []byte) error {
				written = content
				return nil
			},
		}
		indexer := &stubIndexer{
			scanFn: func(_ context.Context, paths []string) error {
				scanned = paths
				return nil
			},
		}
		uc := files.New(&stubFileReader{}, writer, indexer)
		size, err := uc.Create(t.Context(), "docs/new.txt", "hello world")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if size != 11 || string(written) != "hello world" {
			t.Fatalf("size=%d written=%q, want 11, hello world", size, string(written))
		}
		if len(scanned) != 1 || scanned[0] != "docs/new.txt" {
			t.Fatalf("scanned = %v, want [docs/new.txt]", scanned)
		}
	})
}
