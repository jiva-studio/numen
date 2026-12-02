// Package textfile writes a text to a file on this machine.
package textfile

import (
	"context"
	"strings"

	"github.com/jiva-studio/numen/libs/shared/atomicfile"
)

// Writer writes a text file that only its owner can read.
type Writer struct{}

// WriteText replaces the file at path with text, whole or not at all.
func (Writer) WriteText(_ context.Context, path, text string) error {
	return atomicfile.WriteFile(path, strings.NewReader(text), 0o600)
}
