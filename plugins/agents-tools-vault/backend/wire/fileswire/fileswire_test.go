package fileswire_test

import (
	"context"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/agents-tools-vault/backend/api"
	"github.com/jiva-studio/numen/plugins/agents-tools-vault/backend/usecase/files"
	"github.com/jiva-studio/numen/plugins/agents-tools-vault/backend/wire/fileswire"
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

type stubFileWriter struct{}

func (s *stubFileWriter) Write(_ context.Context, _ string, _ []byte, _ domain.FileStat) (domain.FileStat, error) {
	return domain.FileStat{}, nil
}

func (s *stubFileWriter) Create(_ context.Context, _ string, _ []byte) error { return nil }

type stubIndexer struct{}

func (s *stubIndexer) Scan(_ context.Context, _ []string) error { return nil }

func TestReadAndCreateFile(t *testing.T) {
	hash := strings.Repeat("a", 64)
	uc := files.New(&stubFileReader{
		readRangeFn: func(_ context.Context, path string, start, _ int) (host.FileRange, error) {
			return host.FileRange{
				Text:  "hello",
				Start: start,
				Stat:  domain.FileStat{Path: path, Size: 5, Hash: hash},
			}, nil
		},
	}, &stubFileWriter{}, &stubIndexer{})

	if _, err := fileswire.ReadFile(t.Context(), uc, api.FileReadInput{Path: ""}); err == nil {
		t.Fatal("expected error for empty path")
	}

	readOut, err := fileswire.ReadFile(t.Context(), uc, api.FileReadInput{Path: "docs/a.txt", Start: 0, Length: 10})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if readOut.Path != "docs/a.txt" || readOut.Text != "hello" || readOut.Length != 5 || readOut.Size != 5 || readOut.Fingerprint != hash {
		t.Fatalf("unexpected read output: %+v", readOut)
	}

	if _, err := fileswire.CreateFile(t.Context(), uc, api.FileCreateInput{Path: ""}); err == nil {
		t.Fatal("expected error for empty create path")
	}

	createOut, err := fileswire.CreateFile(t.Context(), uc, api.FileCreateInput{Path: "docs/b.txt", Text: "world"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if createOut.Path != "docs/b.txt" || createOut.Size != 5 {
		t.Fatalf("unexpected create output: %+v", createOut)
	}
}
