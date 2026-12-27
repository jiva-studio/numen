// Package testsupport holds the helpers the tests of the backend packages share: PDF workers over a
// compilation cache made once for a test binary, the fixture files, the stubs of the host and the writer
// of text layers over them. Like every call to the host, a call of a stub with a canceled context returns
// the error of the context.
package testsupport

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/tetratelabs/wazero"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/readers-pdf/backend/internal/adapter/pdfium"
	"github.com/jiva-studio/numen/plugins/readers-pdf/backend/usecase/extract"
)

const PluginID = "md.numen.readers.pdf"

// compilationDirVariable names the folder Run makes for the compiled PDFium of the test binary.
const compilationDirVariable = "NUMEN_PDF_TEST_COMPILATION_DIR"

// Run runs the tests of m with a folder for the compiled PDFium and returns the exit code. A package
// calls it from TestMain.
func Run(m *testing.M) int {
	dir, err := os.MkdirTemp("", "numen-pdf-compilation-")
	if err != nil {
		fmt.Fprintf(os.Stderr, "make the compilation folder: %v\n", err)
		return 1
	}
	if err := os.Setenv(compilationDirVariable, dir); err != nil {
		fmt.Fprintf(os.Stderr, "set %s: %v\n", compilationDirVariable, err)
		return 1
	}
	code := m.Run()
	if err := os.RemoveAll(dir); err != nil {
		fmt.Fprintf(os.Stderr, "remove the compilation folder: %v\n", err)
		code = 1
	}
	return code
}

// NewWorkers returns PDF workers that keep the compiled PDFium in the folder Run made, closed when
// the test ends.
func NewWorkers(tb testing.TB) *pdfium.Workers {
	tb.Helper()
	compilation, err := wazero.NewCompilationCacheWithDir(os.Getenv(compilationDirVariable))
	if err != nil {
		tb.Fatal(err)
	}
	workers := pdfium.NewWorkers(pdfium.Options{
		Report: func(what string, err error) { tb.Errorf("%s: %v", what, err) }, CompilationCache: compilation,
		StartTimer: nil, Workers: 0, IdleWorkers: 0,
	})
	tb.Cleanup(func() {
		if err := errors.Join(workers.Close(), compilation.Close(context.WithoutCancel(tb.Context()))); err != nil {
			tb.Error(err)
		}
	})
	return workers
}

// ReadFixture returns the bytes of a PDF file of the testdata folder of the pdfium adapter.
func ReadFixture(tb testing.TB, name string) []byte {
	tb.Helper()
	_, here, _, ok := runtime.Caller(0)
	if !ok {
		tb.Fatal("find the folder of the test support")
	}
	raw, err := os.ReadFile(filepath.Join(filepath.Dir(here), "..", "adapter", "pdfium", "testdata", name))
	if err != nil {
		tb.Fatal(err)
	}
	return raw
}

// NewWriter returns a writer of the text layers of the files in spaces, closed when the test ends. A failure of its
// background work fails the test.
func NewWriter(tb testing.TB, spaces *Spaces, queue host.Queue, engine extract.Engine) *extract.Writer {
	tb.Helper()
	return NewReportingWriter(tb, spaces, queue, engine, func(what string, err error) { tb.Errorf("%s: %v", what, err) })
}

// NewReportingWriter returns the writer NewWriter returns, which passes the failures of its background work to report.
func NewReportingWriter(
	tb testing.TB, spaces *Spaces, queue host.Queue, engine extract.Engine, report func(what string, err error),
) *extract.Writer {
	tb.Helper()
	writer := extract.NewWriter(
		func(id domain.VaultID) extract.Files { return spaces.Get(id).Vault },
		func(id domain.VaultID) host.TextVersions { return spaces.Get(id).Texts },
		func(id domain.VaultID) host.StoreWriter { return spaces.Get(id).Folder },
		queue, engine, report)
	tb.Cleanup(writer.Close)
	return writer
}

// NewFollower returns a follower of the feeds of spaces, closed when the test ends.
func NewFollower(tb testing.TB, spaces *Spaces, writer extract.TextWriter, report func(what string, err error)) *extract.Follower {
	tb.Helper()
	follower := extract.NewFollower(writer, func(id domain.VaultID) extract.Feed {
		space := spaces.Get(id)
		return extract.Feed{Changes: space.Feed, Store: space.Folder}
	}, report)
	tb.Cleanup(follower.Close)
	return follower
}

// CreateText writes the text layer of the file req names and waits for it.
func CreateText(tb testing.TB, writer *extract.Writer, req extract.Request) {
	tb.Helper()
	if err := writer.CreateText(tb.Context(), req); err != nil {
		tb.Fatalf("CreateText: %v", err)
	}
	writer.Wait()
}
