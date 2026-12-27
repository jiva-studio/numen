package vaulttest

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

// templateFlag is the flag of the test binary that holds the path of the database RunTests built.
const templateFlag = "numen.template"

// Template is a database handed out as copies. Each copy is a file of its own, so tests that run
// in parallel share nothing.
type Template struct {
	build func(ctx context.Context, path string) error
}

// NewTemplate takes the function that builds the database.
func NewTemplate(build func(ctx context.Context, path string) error) *Template {
	return &Template{build: build}
}

// RunTests builds the database once, runs the tests of the package over copies of it and returns
// their exit code. The TestMain of the package calls it; a test process has one template.
func (t *Template) RunTests(m *testing.M) int {
	code, err := t.runTests(m)
	if err != nil {
		fmt.Fprintln(os.Stderr, "the index template:", err)
		return max(code, 1)
	}
	return code
}

func (t *Template) runTests(m *testing.M) (code int, err error) {
	dir, err := os.MkdirTemp("", "numen-template")
	if err != nil {
		return 0, err
	}
	defer func() { err = errors.Join(err, os.RemoveAll(dir)) }()

	path := filepath.Join(dir, "template.db")
	if err := t.buildAt(context.Background(), path); err != nil {
		return 0, err
	}
	flag.String(templateFlag, path, "the database the tests copy")
	return m.Run(), nil
}

// GetPath is a copy of the template under the test's own temporary folder.
func (t *Template) GetPath(tb testing.TB) string {
	tb.Helper()
	path := filepath.Join(tb.TempDir(), "index.db")
	t.CopyTo(tb, path)
	return path
}

// CopyTo writes the database at the path given: a copy of the one RunTests built, or a new build in
// a package whose TestMain does not call RunTests.
func (t *Template) CopyTo(tb testing.TB, path string) {
	tb.Helper()
	built := flag.Lookup(templateFlag)
	if built == nil {
		if err := t.buildAt(tb.Context(), path); err != nil {
			tb.Fatal(err)
		}
		return
	}
	body, err := os.ReadFile(built.Value.String())
	if err != nil {
		tb.Fatal(err)
	}
	if err := os.WriteFile(path, body, 0o600); err != nil {
		tb.Fatal(err)
	}
}

func (t *Template) buildAt(ctx context.Context, path string) error {
	if err := t.build(ctx, path); err != nil {
		return err
	}
	for _, suffix := range []string{"-wal", "-shm"} {
		info, err := os.Stat(path + suffix)
		if err == nil && info.Size() > 0 {
			return fmt.Errorf("the template still holds %d bytes in %s", info.Size(), suffix)
		}
	}
	return nil
}
