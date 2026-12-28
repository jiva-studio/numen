package cards

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/conflictcopy"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/edit"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/markdown"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/ulid"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/domain/format"
)

// Save writes the deck or the card model a person edits in a window over its file.
//
// A file that changed since the baseline is written too: the version found goes first into a conflict copy beside it,
// unless it has the text being saved. The prose of a baseline is the text hash the window was given with the file.
// A file that is gone since the baseline is edit.ErrNoNote and is not created. With no baseline a missing file is
// created, and every version found counts as changed. A file that changes at every attempt is edit.ErrStale.
type Save struct {
	write Write
}

func NewSave(cfg Config) Save {
	return Save{write: NewWrite(cfg.Readers, cfg.Writers, cfg.Links, cfg.Index, cfg.Now, cfg.Entropy)}
}

// SaveDeck saves body in the deck at path and returns the version it wrote. The deck is made whole as WriteDeck does.
func (u Save) SaveDeck(
	ctx context.Context, v domain.Vault, path, body string, baseline *edit.Baseline,
) (edit.Baseline, error) {
	if err := edit.CheckSize(path, len(body), format.MaxDeckBytes); err != nil {
		return edit.Baseline{}, err
	}
	whole, _, err := u.write.createWholeBody(ctx, v, path, body)
	if err != nil {
		return edit.Baseline{}, err
	}
	return u.save(ctx, v, savedNote{
		path: path, body: whole, kind: format.TypeDeck, bound: format.MaxDeckBytes, baseline: baseline,
		change: func(doc *markdown.Document) error { return doc.SetBody(whole) },
	})
}

// SaveCardModel saves the templates and the fields in the card model at path and returns the version it wrote.
func (u Save) SaveCardModel(
	ctx context.Context, v domain.Vault, path, body string, fields []string, baseline *edit.Baseline,
) (edit.Baseline, error) {
	if err := edit.CheckSize(path, len(body), edit.MaxBytes); err != nil {
		return edit.Baseline{}, err
	}
	return u.save(ctx, v, savedNote{
		path: path, body: body, kind: format.TypeCardModel, bound: edit.MaxBytes, baseline: baseline,
		change: func(doc *markdown.Document) error { return setCardModel(doc, body, fields) },
	})
}

type savedNote struct {
	path     string
	body     string
	kind     domain.NoteType
	bound    int
	baseline *edit.Baseline
	change   func(doc *markdown.Document) error
}

func (u Save) save(ctx context.Context, v domain.Vault, note savedNote) (edit.Baseline, error) {
	if markdown.IsFrontmatterStart(note.body) {
		return edit.Baseline{}, edit.ErrBodyUnwritable
	}
	var copies []string
	index := func(ctx context.Context, v domain.Vault, paths []string) error {
		return u.write.index(ctx, v, slices.Concat(paths, copies))
	}
	e, getReleaseError := newEdit(u.write.readers, u.write.writers, index, u.write.now, u.write.entropy)
	e.Bound, e.Baseline, e.ShouldOverwrite, e.GetProse = note.bound, note.baseline, note.baseline == nil, getTextHash
	day := u.write.now.Now()
	e.KeepOther = func(ctx context.Context, content []byte) error {
		files, err := e.Open(v)
		if err != nil {
			return err
		}
		copyPath, err := conflictcopy.Keep(ctx, getCopyFiles(files), note.path, day, content)
		if err != nil {
			return err
		}
		copies = append(copies, copyPath)
		return nil
	}

	var textHash string
	written, err := conflictcopy.Save(func() (domain.FileStat, error) {
		return e.Apply(ctx, v, note.path, func(doc *markdown.Document) error {
			if err := u.changeNote(doc, note); err != nil {
				return err
			}
			textHash = getTextHash(doc)
			return nil
		})
	})
	return edit.Baseline{Prose: textHash, FileStat: written}, errors.Join(err, getReleaseError())
}

func (u Save) changeNote(doc *markdown.Document, note savedNote) error {
	if err := note.change(doc); err != nil {
		return err
	}
	if note.baseline != nil {
		return nil
	}
	identifier, err := ulid.NewGenerator(format.NewEntropyReader(u.write.entropy)).NewID(u.write.now.Now())
	// gomutants:disable-next-line BRANCH_IF reason="The entropy of the machine does not fail."
	if err != nil {
		return err
	}
	if _, isPresent := doc.Frontmatter().GetIdentifier(); !isPresent {
		// gomutants:disable-next-line BRANCH_IF reason="The frontmatter of an opened document accepts an identifier."
		if err := doc.Frontmatter().SetIdentifier(identifier); err != nil {
			return err
		}
	}
	return doc.Frontmatter().SetScalar(typeKey, string(note.kind))
}

func getCopyFiles(files edit.Files) conflictcopy.Files {
	return conflictcopy.Files{
		Create: func(ctx context.Context, path string, content []byte) error {
			_, err := files.Create(ctx, path, content)
			return err
		},
		Read: files.Read,
	}
}

// getTextHash identifies what a window edits of a deck or a card model: the declared fields and the body.
func getTextHash(doc *markdown.Document) string {
	fields, _ := doc.Frontmatter().List(fieldsKey)
	body := strings.TrimSuffix(markdown.Normalize(doc.Body()), "\n")
	return domain.HashContent([]byte(strings.Join(append(fields, body), "\x00")))
}
