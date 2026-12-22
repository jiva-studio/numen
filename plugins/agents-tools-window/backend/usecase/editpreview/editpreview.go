// Package editpreview proposes an edit of a note without writing the note.
package editpreview

import (
	"context"
	"errors"
	"fmt"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/markdown"
	"github.com/jiva-studio/numen/plugins/agents-tools-window/backend/diff"
)

var (
	errMissingPath = errors.New("path is required")
	errMissingEdit = errors.New("either proposedText or diff is required")
)

// Vault reads the note the edit is proposed to.
type Vault interface {
	Read(ctx context.Context, path string) ([]byte, domain.FileStat, error)
}

// Files returns the reader of the vault with the identity; the empty identity is the vault the host
// shows. A nil Files means the host offers none.
type Files func(vault domain.VaultID) Vault

// Request is a proposed edit of a note in Vault, the vault the host shows when it is empty. Diff is a
// unified diff to show as it is; otherwise the diff is built from OriginalText, or the prose of the
// note below its frontmatter when that is empty, and ProposedText.
type Request struct {
	Vault        domain.VaultID
	Path         string
	ProposedText string
	OriginalText string
	Diff         string
}

// Preview is the diff of a proposed edit.
type Preview struct {
	Path      string
	Diff      string
	Additions int
	Deletions int
}

// Creator creates previews.
type Creator struct {
	files Files
}

// NewCreator creates a creator that reads notes through files; files may be nil.
func NewCreator(files Files) Creator {
	return Creator{files: files}
}

func (c Creator) Create(ctx context.Context, req Request) (Preview, error) {
	if req.Path == "" {
		return Preview{}, errMissingPath
	}
	if req.ProposedText == "" && req.Diff == "" {
		return Preview{}, errMissingEdit
	}
	return c.prepareDiff(ctx, req)
}

func (c Creator) prepareDiff(ctx context.Context, req Request) (Preview, error) {
	if req.Diff != "" {
		additions, deletions := diff.CountChanges(req.Diff)
		return Preview{Path: req.Path, Diff: req.Diff, Additions: additions, Deletions: deletions}, nil
	}
	original := req.OriginalText
	if original == "" {
		read, err := c.readNote(ctx, req)
		if err != nil {
			return Preview{}, err
		}
		original = read
	}
	diffText, additions, deletions := diff.CreateUnified(req.Path, original, req.ProposedText)
	return Preview{Path: req.Path, Diff: diffText, Additions: additions, Deletions: deletions}, nil
}

func (c Creator) readNote(ctx context.Context, req Request) (string, error) {
	if c.files == nil {
		return "", nil
	}
	vault := c.files(req.Vault)
	if vault == nil {
		return "", nil
	}
	data, _, err := vault.Read(ctx, req.Path)
	if errors.Is(err, host.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("read the note %s: %w", req.Path, err)
	}
	doc, err := markdown.Open(data)
	if err != nil {
		return "", fmt.Errorf("read the note %s: %w", req.Path, err)
	}
	return doc.Body(), nil
}
