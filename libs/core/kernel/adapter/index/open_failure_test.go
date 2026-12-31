package index

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

type sqliteOpenError int

func (c sqliteOpenError) Error() string { return "sqlite open failed" }
func (c sqliteOpenError) Code() int     { return int(c) }

func TestGetOpenFailureDistinguishesTheCodeAndThePathType(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	file := filepath.Join(dir, "index.db")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		name string
		path string
		code sqliteOpenError
		want OpenFailure
	}{
		{"cannot open an existing file", file, 14, CannotCreate},
		{"cannot open a directory", dir, 14, PathIsFolder},
		{"database error at a directory", dir, 26, NotAnIndex},
		{"permission error at a directory", dir, 3, OtherOpenFailure},
	} {
		t.Run(test.name, func(t *testing.T) {
			err := fmt.Errorf("opening %s: %w", test.path, test.code)
			got, ok := GetOpenFailure(test.path, err)
			if !ok || got == 0 || got != test.want {
				t.Errorf("GetOpenFailure = %v, %v, want %v, true", got, ok, test.want)
			}
		})
	}
}

func TestGetOpenFailure(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	corrupt := filepath.Join(dir, "corrupt.db")
	if err := os.WriteFile(corrupt, []byte("PK\x03\x04 not a database"), 0o644); err != nil {
		t.Fatal(err)
	}
	folder := filepath.Join(dir, "folder.db")
	if err := os.Mkdir(folder, 0o755); err != nil {
		t.Fatal(err)
	}
	missing := filepath.Join(dir, "missing", "index.db")

	tests := map[string]struct {
		path string
		want OpenFailure
	}{
		"a file that is not a database": {corrupt, NotAnIndex},
		"a path that is a folder":       {folder, PathIsFolder},
		"a folder that does not exist":  {missing, CannotCreate},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			db, err := Open(t.Context(), test.path)
			if err == nil {
				if closeErr := db.Close(); closeErr != nil {
					t.Error(closeErr)
				}
				t.Fatalf("%s opened as an index", test.path)
			}
			got, ok := GetOpenFailure(test.path, err)
			if !ok || got != test.want {
				t.Errorf("GetOpenFailure = %v, %v, want %v, true", got, ok, test.want)
			}
		})
	}

	for _, err := range []error{nil, errors.New("no result code")} {
		if got, ok := GetOpenFailure(dir, err); got != 0 || ok {
			t.Errorf("GetOpenFailure(%v) = %v, %v, want zero, false", err, got, ok)
		}
	}
}
