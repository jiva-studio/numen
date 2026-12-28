package edit

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"strings"
	"time"

	"github.com/jiva-studio/numen/libs/shared/note/domain"
	"github.com/jiva-studio/numen/libs/shared/note/markdown"
	"github.com/jiva-studio/numen/libs/shared/note/ulid"
)

// Files is the vault's files as an edit works them.
type Files interface {
	Reader
	// Write replaces the file if it still matches the file stat, else it returns ErrStale.
	// An empty file stat disables the staleness check.
	Write(ctx context.Context, path string, content []byte, stat domain.FileStat) (domain.FileStat, error)
	// Create makes the file, or returns ErrStale when one is there.
	Create(ctx context.Context, path string, content []byte) (domain.FileStat, error)
	// Lock holds the vault's writers until the release is called.
	Lock(ctx context.Context) (release func(), err error)
}

// IndexUpdater updates the named notes in the index. A write is reported complete
// after its changes are searchable.
type IndexUpdater func(ctx context.Context, v domain.Vault, paths []string) error

// Baseline is what a caller last saw of the note it is saving.
// Prose is compared first: equal text is unchanged whatever the file size and
// time, which a synchronizer, a checkout or a touch change alone.
// FileStat answers for text that did move: a note with the hash of the last write is the note this
// caller put there.
type Baseline struct {
	Prose    string
	FileStat domain.FileStat
}

func (s *Baseline) isStale(on domain.FileStat, prose string) bool {
	if s == nil {
		return false
	}
	return prose != s.Prose && on.Hash != s.FileStat.Hash
}

// IsSameProse reports whether two texts differ at most in the line break that ends them.
func IsSameProse(a, b string) bool {
	return strings.TrimSuffix(a, "\n") == strings.TrimSuffix(b, "\n")
}

// Clock gets the current time.
type Clock interface {
	Now() time.Time
}

// Edit is what every change to the contents of an existing note needs.
//
// It is one function because the shape is always the same and the rules in it are easy to forget one
// at a time: read, refuse what cannot be read, write the identifier because this is an edit, change
// the one thing, put it back, and update the index.
//
// Without KeepOther a note that changed since the baseline is refused with ErrStale. KeepOther receives the content of
// such a note, and the note is written after it returns nil; it is not called when the new prose equals the prose of the
// note. With KeepOther and no baseline every note counts as changed, a note that is missing is ErrNoNote when there is a
// baseline, and ErrStale means that the note changed during the edit, which the caller can repeat.
//
// GetProse gets the text of a note that is compared with the baseline and with the new version. The default is the
// normalized body. Baseline.Prose has the same form.
type Edit struct {
	Open    func(v domain.Vault) (Files, error)
	Index   IndexUpdater
	Clock   Clock
	Entropy io.Reader

	FileStat        domain.FileStat
	ShouldOverwrite bool
	Bound           int
	Baseline        *Baseline
	KeepOther       func(ctx context.Context, content []byte) error
	GetProse        func(doc *markdown.Document) string
}

// Apply makes one change to the note at path and puts it back.
func (e Edit) Apply(ctx context.Context, v domain.Vault, path string, change func(*markdown.Document) error) (domain.FileStat, error) {
	content, err := e.applyChange(ctx, v, path, change)
	if err != nil {
		return domain.FileStat{}, err
	}
	// The file is on disk, so the file stat is stored alongside whatever the index update produced and a
	// caller can tell the two apart.
	if e.Index == nil {
		return content, nil
	}
	// The file is written, so the index follows it even when the caller is canceled.
	return content, WrapIndexOutdated(e.Index(context.WithoutCancel(ctx), v, []string{path}), path)
}

func (e Edit) applyChange(
	ctx context.Context, v domain.Vault, path string, change func(*markdown.Document) error,
) (domain.FileStat, error) {
	files, err := e.Open(v)
	if err != nil {
		return domain.FileStat{}, err
	}
	release, err := files.Lock(ctx)
	if err != nil {
		return domain.FileStat{}, err
	}
	defer release()

	rule := e.getChangeRule()
	note, err := e.findNote(ctx, files, path, rule)
	if err != nil {
		return domain.FileStat{}, err
	}
	write, err := rule.planWrite(note)
	if err != nil {
		return domain.FileStat{}, err
	}
	doc, err := markdown.Open(note.content)
	if err != nil {
		return domain.FileStat{}, fmt.Errorf("%s: %w", path, err)
	}
	note.prose = e.getProse(doc)
	if err := rule.checkChange(note); err != nil {
		return domain.FileStat{}, err
	}

	content, err := e.changeDocument(path, doc, change)
	if err != nil {
		return domain.FileStat{}, err
	}
	if err := rule.keepVersion(ctx, note, e.getProse(doc)); err != nil {
		return domain.FileStat{}, err
	}
	return write(ctx, files, content)
}

func (e Edit) getProse(doc *markdown.Document) string {
	if e.GetProse != nil {
		return e.GetProse(doc)
	}
	return markdown.Normalize(doc.Body())
}

func (e Edit) changeDocument(path string, doc *markdown.Document, change func(*markdown.Document) error) ([]byte, error) {
	if err := change(doc); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	if err := e.addIdentifier(doc); err != nil {
		return nil, err
	}

	// Every change to a note's contents passes through here, so the size limit is checked
	// once, against the content being written.
	content := doc.Bytes()
	if err := CheckSize(path, len(content), e.Bound); err != nil {
		return nil, err
	}
	return content, nil
}

func (e Edit) findNote(ctx context.Context, files Reader, path string, rule changeRule) (foundNote, error) {
	note := foundNote{path: path}
	// The file stat is read before the file bytes, matching the order in which a read
	// returns them.
	if rule.isStatCompared() {
		note.stat, note.statErr = files.StatFile(ctx, path)
	}
	content, err := files.Read(ctx, path)
	if rule.isReadStale(note.statErr, err) {
		return foundNote{}, fmt.Errorf("read %s: %w", path, ErrStale)
	}
	if err != nil && (!e.ShouldOverwrite || !errors.Is(err, fs.ErrNotExist)) {
		return foundNote{}, fmt.Errorf("read %s: %w", path, MapMissingNote(err))
	}
	note.content = content
	if note.statErr == nil {
		note.stat.Hash = domain.HashContent(content)
	}
	return note, nil
}

func (e Edit) addIdentifier(doc *markdown.Document) error {
	if _, carried := doc.Frontmatter().GetIdentifier(); carried || e.ShouldOverwrite {
		return nil
	}
	identifier, err := ulid.NewGenerator(e.Entropy).NewID(e.Clock.Now())
	if err != nil {
		return err
	}
	return doc.Frontmatter().SetIdentifier(identifier)
}
