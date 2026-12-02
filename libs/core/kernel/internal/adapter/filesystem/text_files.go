package filesystem

import (
	"context"
	"strings"

	"github.com/jiva-studio/numen/libs/shared/atomicfile"
)

// TextFiles writes a text as a file that only its owner can read.
type TextFiles struct{}

// WriteText replaces the file at path with text, whole or not at all.
func (TextFiles) WriteText(_ context.Context, path, text string) error {
	return atomicfile.WriteFile(path, strings.NewReader(text), 0o600)
}
