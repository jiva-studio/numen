package hostports_test

import (
	"context"
	"errors"
	"syscall"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/internal/adapter/hostports"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/ports"
)

type failingWriter struct{ err error }

func (w failingWriter) Write(context.Context, string, []byte, domain.FileStat) (domain.FileStat, error) {
	return domain.FileStat{}, w.err
}

func (w failingWriter) Create(context.Context, string, []byte) error { return w.err }

func (w failingWriter) Lock(context.Context) (func() error, error) { return nil, w.err }

func (w failingWriter) Scan(context.Context, []string) error { return w.err }

func openWriter(t *testing.T, failure error) ports.VaultWriter {
	t.Helper()
	writers := hostports.Writers{GetVault: func(domain.VaultID) ports.HostVault {
		return ports.HostVault{Writer: failingWriter{err: failure}}
	}}
	out, err := writers.Open(domain.Vault{})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestCreateReportsAFileInTheWayOfAFolder(t *testing.T) {
	for name, failure := range map[string]error{
		"a file at the note":   host.ErrAlreadyExists,
		"a file at the folder": syscall.ENOTDIR,
	} {
		t.Run(name, func(t *testing.T) {
			err := openWriter(t, failure).Create(t.Context(), "a/b.md", nil)
			if !errors.Is(err, ports.ErrAlreadyExists) {
				t.Errorf("the error is %v", err)
			}
		})
	}
}

func TestWriteReportsAFileInTheWayOfAFolder(t *testing.T) {
	_, err := openWriter(t, syscall.ENOTDIR).Write(t.Context(), "a/b.md", nil, domain.FileStat{})
	if !errors.Is(err, ports.ErrAlreadyExists) {
		t.Errorf("the error is %v", err)
	}
}
