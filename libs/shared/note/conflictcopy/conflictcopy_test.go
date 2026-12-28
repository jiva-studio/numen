package conflictcopy_test

import (
	"context"
	"errors"
	"io/fs"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/shared/note/conflictcopy"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
	"github.com/jiva-studio/numen/libs/shared/note/edit"
)

var errDisk = errors.New("the disk did not answer")

func getDay() time.Time { return time.Date(2026, time.March, 2, 12, 0, 0, 0, time.UTC) }

func getFiles(content map[string]string) conflictcopy.Files {
	return conflictcopy.Files{
		Create: func(_ context.Context, path string, added []byte) error {
			if _, isPresent := content[path]; isPresent {
				return edit.ErrStale
			}
			content[path] = string(added)
			return nil
		},
		Read: func(_ context.Context, path string) ([]byte, error) {
			found, isPresent := content[path]
			if !isPresent {
				return nil, fs.ErrNotExist
			}
			return []byte(found), nil
		},
	}
}

func TestKeep_TakesTheFirstNameWithoutAnotherContent(t *testing.T) {
	const first, second = "decks/Birds (conflict 2026-03-02).md", "decks/Birds (conflict 2026-03-02 2).md"
	for name, c := range map[string]struct {
		files map[string]string
		want  string
	}{
		"a free name":                   {map[string]string{}, first},
		"a copy of the same content":    {map[string]string{first: "robin"}, first},
		"a copy of a different content": {map[string]string{first: "wren"}, second},
	} {
		got, err := conflictcopy.Keep(t.Context(), getFiles(c.files), "decks/Birds.md", getDay(), []byte("robin"))

		if err != nil || got != c.want || c.files[c.want] != "robin" {
			t.Errorf("%s: the copy is %q (%v) with %q, want %q", name, got, err, c.files[c.want], c.want)
		}
	}
}

func TestKeep_ReturnsTheErrorOfACopyThatIsNotCreated(t *testing.T) {
	files := getFiles(map[string]string{})
	files.Create = func(context.Context, string, []byte) error { return errDisk }

	if got, err := conflictcopy.Keep(t.Context(), files, "Birds.md", getDay(), nil); !errors.Is(err, errDisk) || got != "" {
		t.Errorf("the copy is %q (%v), want %v", got, err, errDisk)
	}
}

func TestKeep_ReportsNoFreeName(t *testing.T) {
	files := getFiles(map[string]string{})
	files.Create = func(context.Context, string, []byte) error { return edit.ErrStale }

	_, err := conflictcopy.Keep(t.Context(), files, "Birds.md", getDay(), nil)

	if !errors.Is(err, domain.ErrNoFreeName) || !errors.Is(err, edit.ErrStale) {
		t.Errorf("the error is %v, want %v and %v", err, domain.ErrNoFreeName, edit.ErrStale)
	}
}

func TestSave_RepeatsOnlyAWriteOfAChangedFile(t *testing.T) {
	for name, c := range map[string]struct {
		failures []error
		want     error
		attempts int
	}{
		"no change":      {nil, nil, 1},
		"one change":     {[]error{edit.ErrStale}, nil, 2},
		"endless change": {[]error{edit.ErrStale, edit.ErrStale, edit.ErrStale, edit.ErrStale, edit.ErrStale}, edit.ErrStale, 4},
		"another error":  {[]error{errDisk}, errDisk, 1},
		"no free name":   {[]error{errors.Join(domain.ErrNoFreeName, edit.ErrStale)}, domain.ErrNoFreeName, 1},
	} {
		attempts := 0
		_, err := conflictcopy.Save(func() (int, error) {
			attempts++
			if attempts <= len(c.failures) {
				return 0, c.failures[attempts-1]
			}
			return attempts, nil
		})

		if !errors.Is(err, c.want) || attempts != c.attempts {
			t.Errorf("%s: %d attempts (%v), want %d (%v)", name, attempts, err, c.attempts, c.want)
		}
	}
}
