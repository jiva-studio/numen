package hosttest

import (
	"context"
	"errors"
	"fmt"
	"path"
	"strings"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	notesdomain "github.com/jiva-studio/numen/libs/shared/note/domain"
	notesmarkdown "github.com/jiva-studio/numen/libs/shared/note/markdown"
)

// untitledName is the title a related note created without one takes, numbered from 2 when taken.
const untitledName = "Untitled note"

// CreateRelatedNote creates a note in the folder of from whose frontmatter links to from by its name with the
// inverse of role, as the host does, and returns its path. An empty title takes the first free numbered
// "Untitled note"; a title whose file exists fails with host.ErrAlreadyExists.
func (v *Vault) CreateRelatedNote(ctx context.Context, from string, role domain.LinkRole, title string) (string, error) {
	v.world.mu.Lock()
	defer v.world.mu.Unlock()
	if err := v.checkNote(ctx, from); err != nil {
		return "", err
	}
	inverse, isInvertible := notesdomain.GetInverseRole(role)
	if !isInvertible || !notesdomain.IsConnectionRole(role) {
		return "", fmt.Errorf("%w: %q of %q", notesdomain.ErrNotCreatable, role, from)
	}
	link := domain.Link{
		Target: notesdomain.ParseAddress(strings.TrimSuffix(path.Base(from), path.Ext(from))),
		Role:   inverse, Type: "", Note: "", Label: "", Marker: notesdomain.MarkerNone,
	}
	folder := path.Dir(from)
	if folder == "." {
		folder = ""
	}
	if strings.TrimSpace(title) != "" {
		return v.createLinkedNote(folder, strings.TrimSpace(title), link)
	}
	for attempt := 1; attempt <= 100; attempt++ {
		name := untitledName
		if attempt > 1 {
			name = fmt.Sprintf("%s %d", untitledName, attempt)
		}
		created, err := v.createLinkedNote(folder, name, link)
		if !errors.Is(err, host.ErrAlreadyExists) {
			return created, err
		}
	}
	return "", notesdomain.ErrNoFreeName
}

func (v *Vault) createLinkedNote(folder, title string, link domain.Link) (string, error) {
	name, isExact, err := notesdomain.CreateFilename(title)
	if err != nil {
		return "", err
	}
	notePath := path.Join(folder, name+notesdomain.NoteExtension)
	if v.isPresent(notePath) {
		return "", fmt.Errorf("%s: %w", notePath, host.ErrAlreadyExists)
	}
	doc, err := notesmarkdown.Open(nil)
	if err != nil {
		return "", err
	}
	if !isExact {
		if err := doc.Frontmatter().SetTitle(title); err != nil {
			return "", err
		}
	}
	if err := doc.Links().Add(link); err != nil {
		return "", err
	}
	if _, err := v.files.create(notePath, doc.Bytes()); err != nil {
		return "", err
	}
	v.rescan(notePath)
	return notePath, nil
}
