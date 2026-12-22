package notes

import (
	"context"
	"errors"
	"fmt"
	pathpkg "path"
	"strings"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/edit"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/markdown"
	"github.com/jiva-studio/numen/plugins/agents-tools-vault/backend/fingerprint"
	"github.com/jiva-studio/numen/plugins/agents-tools-vault/backend/folder"
	"github.com/jiva-studio/numen/plugins/agents-tools-vault/backend/ports"
)

// NewNote is a note to create: its title, the folder it is created in, its prose, and, when Related is not
// empty, the existing note it is connected to and the role of the new note relative to it.
type NewNote struct {
	Title   string
	Folder  string
	Text    string
	Related string
	Role    string
}

// Creator creates the notes of one vault.
type Creator struct {
	notes   *UseCase
	related ports.RelatedNoteCreator
	mover   ports.NoteMover
}

// NewCreator creates a Creator that writes notes through notes, connects them through related and moves them
// through mover.
func NewCreator(notes *UseCase, related ports.RelatedNoteCreator, mover ports.NoteMover) *Creator {
	return &Creator{notes: notes, related: related, mover: mover}
}

// Create creates the note with its prose and updates the index for it. The title names the file. Without
// Related the note is created in Folder, the vault root when Folder is empty or "/". With Related the host
// creates the note in the folder of the related note with a link to it, and the note is moved to Folder when
// Folder is given. A text that begins with a frontmatter block is rejected, and so is a file that exists.
func (c *Creator) Create(ctx context.Context, in NewNote) (WrittenNote, error) {
	title := strings.TrimSpace(in.Title)
	if title == "" {
		return WrittenNote{}, errors.New("title is required")
	}
	if markdown.IsFrontmatterStart(in.Text) {
		return WrittenNote{}, fmt.Errorf("%s is not created: %w", title, edit.ErrBodyUnwritable)
	}
	if strings.TrimSpace(in.Related) == "" {
		if in.Role != "" {
			return WrittenNote{}, errors.New("role needs a related note")
		}
		return c.createAlone(ctx, title, in.Folder, in.Text)
	}
	path, err := c.createNoteWithLink(ctx, title, in)
	if err != nil {
		return WrittenNote{}, err
	}
	return c.notes.change(ctx, path, domain.FileStat{}, func(doc *markdown.Document) error { return doc.SetBody(in.Text) })
}

func (c *Creator) createAlone(ctx context.Context, title, folderName, text string) (WrittenNote, error) {
	name, isExact, err := domain.CreateFilename(title)
	if err != nil {
		return WrittenNote{}, fmt.Errorf("%s is not created: %w", title, err)
	}
	path := folder.GetPrefix(folderName) + name + domain.NoteExtension
	doc, err := markdown.Open(nil)
	if err != nil {
		return WrittenNote{}, fmt.Errorf("%s is not created: %w", path, err)
	}
	if err := doc.SetBody(text); err != nil {
		return WrittenNote{}, fmt.Errorf("%s is not created: %w", path, err)
	}
	if !isExact {
		if err := doc.Frontmatter().SetTitle(title); err != nil {
			return WrittenNote{}, fmt.Errorf("%s is not created: %w", path, err)
		}
	}
	content := doc.Bytes()
	if err := c.notes.writer.Create(ctx, path, content); err != nil {
		return WrittenNote{}, fmt.Errorf("%s cannot be created: %w", path, err)
	}
	stat, err := c.notes.reader.StatFile(ctx, path)
	if err != nil {
		return WrittenNote{}, fmt.Errorf("%s cannot be read: %w", path, err)
	}
	if err := c.notes.index.Scan(ctx, []string{path}); err != nil {
		return WrittenNote{}, fmt.Errorf("%s cannot be indexed: %w", path, err)
	}
	return WrittenNote{Path: path, Fingerprint: fingerprint.Format(stat), Bytes: len(content)}, nil
}

func (c *Creator) createNoteWithLink(ctx context.Context, title string, in NewNote) (string, error) {
	role := domain.LinkRole(in.Role)
	if role != domain.RoleParent && role != domain.RoleChild && role != domain.RoleJump {
		return "", fmt.Errorf("invalid role %q: use parent, child or jump", in.Role)
	}
	from := c.notes.resolver.Resolve(ctx, in.Related)
	path, err := c.related.CreateRelatedNote(ctx, from, role, title)
	if err != nil {
		return "", fmt.Errorf("%s cannot be created as the %s of %s: %w", title, role, from, err)
	}
	if strings.TrimSpace(in.Folder) == "" {
		return path, nil
	}
	return c.move(ctx, path, in.Folder)
}

func (c *Creator) move(ctx context.Context, path, folderName string) (string, error) {
	target := strings.TrimSuffix(folder.GetPrefix(folderName), "/")
	current := pathpkg.Dir(path)
	if current == "." {
		current = ""
	}
	if current == target {
		return path, nil
	}
	moved, err := c.mover.MoveNotes(ctx, []string{path}, target)
	if err == nil && len(moved) != 1 {
		err = fmt.Errorf("the host returned %d moves for one note", len(moved))
	}
	if err == nil {
		err = moved[0].Err
	}
	if err != nil {
		return "", fmt.Errorf("%s was created and cannot be moved to %s: %w", path, folderName, err)
	}
	if moved[0].Move.IsMoved {
		return moved[0].Move.To, nil
	}
	return path, nil
}
