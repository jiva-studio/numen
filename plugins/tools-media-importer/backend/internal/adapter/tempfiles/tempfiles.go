// Package tempfiles manages temporary files and directories for media downloads.
package tempfiles

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/jiva-studio/numen/plugins/tools-media-importer/backend/usecase/download"
)

// Files reads and writes temporary files and directories on the machine.
type Files struct{}

// WriteTemp writes content to a new temporary file matching pattern and returns its path.
func (Files) WriteTemp(pattern string, content []byte) (string, error) {
	tempFile, err := os.CreateTemp("", pattern)
	if err != nil {
		return "", err
	}
	_, writeErr := tempFile.Write(content)
	if err := errors.Join(writeErr, tempFile.Close()); err != nil {
		return "", errors.Join(err, os.Remove(tempFile.Name()))
	}
	return tempFile.Name(), nil
}

// ReadDir reads the named directory and returns its entries and the bytes each holds. An entry deleted
// while it is read is left out.
func (Files) ReadDir(dir string) ([]download.FileEntry, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	out := make([]download.FileEntry, 0, len(entries))
	for _, entry := range entries {
		info, err := entry.Info()
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		out = append(out, download.FileEntry{Name: entry.Name(), Size: info.Size()})
	}
	return out, nil
}

// Delete deletes the named file. A file that is not there is deleted already.
func (Files) Delete(path string) error {
	// gomutants:disable-next-line EXPRESSION_REMOVE reason="A successful removal returns nil in either branch."
	if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

func (Files) CopyFile(path string, into io.Writer) (err error) {
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, file.Close()) }()
	_, err = io.Copy(into, file)
	return err
}

// WithTempDir creates a temporary directory matching pattern, calls fn with its path, and removes it.
func (Files) WithTempDir(pattern string, fn func(dir string) error) (err error) {
	dir, err := os.MkdirTemp("", pattern)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, os.RemoveAll(dir)) }()
	return fn(dir)
}

// Join joins the path of a directory and the name of a file in it with the separator of the machine.
func (Files) Join(dir, name string) string {
	return filepath.Join(dir, name)
}
