// Package conflictcopy exposes the conflict copies of the notes library to plugins.
package conflictcopy

import (
	"context"
	"time"

	notesconflictcopy "github.com/jiva-studio/numen/libs/shared/note/conflictcopy"
)

// Files creates and reads the copies. Create returns edit.ErrStale for a path that holds a file.
type Files = notesconflictcopy.Files

// Keep puts content beside the file at path and returns the path of the copy. A copy of the day that already holds the
// content is returned and no other is made. No free name is edit.ErrStale.
func Keep(ctx context.Context, files Files, path string, day time.Time, content []byte) (string, error) {
	return notesconflictcopy.Keep(ctx, files, path, day, content)
}

// Save runs write again while the file changes under it, which write returns as edit.ErrStale, and returns that error
// when the file changes at every attempt.
func Save[T any](write func() (T, error)) (T, error) { return notesconflictcopy.Save(write) }
