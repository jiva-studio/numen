package note

import (
	"context"
	pathpkg "path"
	"slices"
	"strings"

	"github.com/jiva-studio/numen/libs/shared/note/domain"
	"github.com/jiva-studio/numen/libs/shared/note/edit"
	"github.com/jiva-studio/numen/libs/shared/note/markdown"
	"github.com/jiva-studio/numen/libs/shared/note/ulid"

	"github.com/jiva-studio/numen/libs/core/kernel/port/machineport"
	"github.com/jiva-studio/numen/libs/core/kernel/port/vaultport"
)

// Create makes a note.
//
// The title is the whole of the naming: the file is named after it, and a note
// is shown by its `title`, else by its filename. A title the filename cannot
// carry whole is written into the frontmatter, and nothing else writes that key.
type Create struct {
	writers   NoteWriters
	names     edit.NameQueries
	index     edit.IndexUpdater
	now       machineport.Clock
	entropy   machineport.Entropy
	admission vaultport.WriteAdmission
}

// NewCreate builds the use case that creates notes.
func NewCreate(
	writers NoteWriters, names edit.NameQueries, index edit.IndexUpdater, now machineport.Clock, entropy machineport.Entropy, admission vaultport.WriteAdmission,
) Create {
	return Create{writers: writers, names: names, index: getIndexUpdater(index), now: now, entropy: entropy, admission: admission}
}

// NewNote is what to make. Create resolves Named into Links.
type NewNote struct {
	Title string
	Body  string
	Path  string
	Links []domain.Link
	Named []NamedLink
}

// CreateResult is the note that now exists. IndexOutdated is true when it is on disk and the index did not
// follow.
type CreateResult struct {
	Path          string
	ID            string
	Title         string
	Shares        []string
	IndexOutdated bool
}

// Execute creates the note. A blank title makes an untitled note under the lowest free "Untitled note N",
// and fails with domain.ErrNoFreeName when every numbered name is taken.
// A note that is on disk is answered with where it is, whether or not the index followed: IndexOutdated says
// it did not, with no error.
// A link in Named that names no note, or one with no address, is ErrInvalidLink and nothing is created.
func (u Create) Execute(ctx context.Context, v domain.Vault, in NewNote) (CreateResult, error) {
	made, err := u.create(ctx, v, in)
	if isIndexOutdated(err) {
		made.IndexOutdated = true
		return made, nil
	}
	return made, err
}

func (u Create) create(ctx context.Context, v domain.Vault, in NewNote) (CreateResult, error) {
	if strings.TrimSpace(in.Title) == "" {
		return u.executeUntitled(ctx, v, in)
	}
	in, err := u.resolveNamedNote(ctx, v, in)
	if err != nil {
		return CreateResult{}, err
	}
	return writeUnder(ctx, v, u.admission, func() (CreateResult, error) { return u.createTitledNote(ctx, v, in) })
}

func (u Create) resolveNamedNote(ctx context.Context, v domain.Vault, in NewNote) (NewNote, error) {
	links, err := resolveNamedLinks(ctx, u.names, v, in.Named)
	if err != nil {
		return in, err
	}
	in.Links = append(slices.Clone(in.Links), links...)
	in.Named = nil
	return in, nil
}

func (u Create) createTitledNote(ctx context.Context, v domain.Vault, in NewNote) (CreateResult, error) {
	title := strings.TrimSpace(in.Title)
	name, exact, err := domain.CreateFilename(title)
	if err != nil {
		return CreateResult{}, err
	}
	path := pathpkg.Join(in.Path, name+domain.NoteExtension)

	// Before anything is made: a link the note cannot carry leaves no file.
	for _, link := range in.Links {
		if err := CheckWritable(link); err != nil {
			return CreateResult{}, err
		}
	}

	identifier, err := ulid.NewGenerator(u.entropy).NewID(u.now.Now())
	if err != nil {
		return CreateResult{}, err
	}

	content, err := writeTitle(markdown.Create(identifier, in.Body), title, exact)
	if err != nil {
		return CreateResult{}, err
	}
	content, err = writeLinks(content, in.Links)
	if err != nil {
		return CreateResult{}, err
	}

	if err := edit.CheckSize(path, len(content), edit.MaxBytes); err != nil {
		return CreateResult{}, err
	}

	writer, err := u.writers.OpenNoteWriter(v)
	if err != nil {
		return CreateResult{}, err
	}
	// Whether the path was free is the filesystem's to answer, at the moment
	// the file is made.
	if err := writer.Create(ctx, path, content); err != nil {
		return CreateResult{}, err
	}

	// The note is on disk from here on, so everything after it answers with
	// where it is, whether or not it succeeds.
	made := CreateResult{Path: path, ID: identifier, Title: title}
	if err := u.updateIndex(ctx, v, path); err != nil {
		return made, err
	}
	shares, err := u.names.ListNamedPaths(ctx, v.ID, domain.GetBasename(path))
	if err != nil {
		return made, err
	}
	made.Shares = removePath(shares, path)
	return made, nil
}

func writeTitle(content []byte, title string, exact bool) ([]byte, error) {
	if exact {
		return content, nil
	}
	doc, err := markdown.Open(content)
	if err != nil {
		return nil, err
	}
	if err := doc.Frontmatter().SetTitle(title); err != nil {
		return nil, err
	}
	return doc.Bytes(), nil
}

func writeLinks(content []byte, links []domain.Link) ([]byte, error) {
	doc, err := markdown.Open(content)
	if err != nil {
		return nil, err
	}
	for _, link := range links {
		if err := doc.Links().Add(link); err != nil {
			return nil, err
		}
	}
	return doc.Bytes(), nil
}

func (u Create) updateIndex(ctx context.Context, v domain.Vault, paths ...string) error {
	// The files are written, so the index follows them even when the caller is canceled.
	return edit.WrapIndexOutdated(u.index(context.WithoutCancel(ctx), v, paths), paths...)
}

func removePath(paths []string, path string) []string {
	var out []string
	for _, p := range paths {
		if p != path {
			out = append(out, p)
		}
	}
	return out
}
