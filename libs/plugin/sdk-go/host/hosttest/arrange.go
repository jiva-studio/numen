package hosttest

import (
	"context"
	"fmt"
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	notesdomain "github.com/jiva-studio/numen/libs/shared/note/domain"
	"github.com/jiva-studio/numen/libs/shared/pathscope"
)

// trashDir is the folder of the vault that removed notes are moved to.
const trashDir = ".trash"

// MoveNotes moves each file to the folder under its own filename. It repairs no link.
func (v *Vault) MoveNotes(ctx context.Context, paths []string, folder string) ([]host.NoteMove, error) {
	v.world.mu.Lock()
	defer v.world.mu.Unlock()
	if err := v.checkContext(ctx); err != nil {
		return nil, err
	}
	if folder != "" && !isInside(folder) {
		return nil, host.ErrOutside
	}
	out := make([]host.NoteMove, 0, len(paths))
	for _, from := range paths {
		one := host.NoteMove{Move: domain.MoveResult{From: from}}
		target := path.Join(folder, path.Base(from))
		one.Err = v.checkFile(ctx, from)
		if one.Err == nil && target != from {
			one.Err = v.moveFile(from, target)
		}
		if one.Err == nil && target != from {
			one.Move.To, one.Move.IsMoved = target, true
		}
		out = append(out, one)
	}
	return out, nil
}

// RemoveNotes moves each note to `.trash/<path>`, or to a numbered name there when the trash has one,
// and reports the notes whose links pointed to it and are now broken.
func (v *Vault) RemoveNotes(ctx context.Context, paths []string) ([]host.NoteRemoval, error) {
	v.world.mu.Lock()
	defer v.world.mu.Unlock()
	if err := v.checkContext(ctx); err != nil {
		return nil, err
	}
	out := make([]host.NoteRemoval, 0, len(paths))
	for _, notePath := range paths {
		one := host.NoteRemoval{Path: notePath}
		one.Err = v.checkNote(ctx, notePath)
		if one.Err == nil {
			one.TrashPath, one.BrokenLinks, one.Err = v.moveNoteToTrash(notePath)
		}
		out = append(out, one)
	}
	return out, nil
}

func (v *Vault) moveNoteToTrash(notePath string) (string, []string, error) {
	backlinks := v.getBacklinks(v.parsed(), notePath)
	target := path.Join(trashDir, notePath)
	for attempt := 2; v.isPresent(target); attempt++ {
		ext := path.Ext(notePath)
		target = path.Join(trashDir, strings.TrimSuffix(notePath, ext)+"-"+strconv.Itoa(attempt)+ext)
	}
	if err := v.moveFile(notePath, target); err != nil {
		return "", nil, err
	}
	return target, v.getDanglingLinks(backlinks), nil
}

func (v *Vault) getDanglingLinks(links []domain.ResolvedLink) []string {
	notes := v.parsed()
	var out []string
	for _, link := range links {
		if _, isIndexed := notes[link.From]; !isIndexed {
			continue
		}
		again := domain.ResolvedLink{Link: link.Link, From: link.From}
		v.resolve(notes, link.From, &again)
		if again.To == "" && !slices.Contains(out, link.From) {
			out = append(out, link.From)
		}
	}
	return out
}

func (v *Vault) checkFile(ctx context.Context, filePath string) error {
	if err := v.check(ctx, filePath); err != nil {
		return err
	}
	if isIgnored(filePath) {
		return host.ErrNotANote
	}
	if _, err := v.files.stat(filePath); err != nil {
		return err
	}
	return v.unwritable[filePath]
}

func (v *Vault) checkNote(ctx context.Context, notePath string) error {
	if v.isFolder(notePath) {
		return host.ErrNotANote
	}
	if err := v.checkFile(ctx, notePath); err != nil {
		return err
	}
	if !isNote(notePath) {
		return host.ErrNotANote
	}
	return nil
}

func (v *Vault) isFolder(folder string) bool {
	paths, err := v.files.listPaths()
	if err != nil {
		return false
	}
	for _, filePath := range paths {
		if strings.HasPrefix(filePath, folder+"/") {
			return true
		}
	}
	return false
}

func (v *Vault) isPresent(filePath string) bool {
	_, err := v.files.stat(filePath)
	return err == nil
}

func (v *Vault) moveFile(from, target string) error {
	if !strings.EqualFold(from, target) && v.isPresent(target) {
		return notesdomain.NewDetailError(fmt.Sprintf("%s already exists; %s is not moved", target, from), host.ErrAlreadyExists)
	}
	content, err := v.files.read(from)
	if err != nil {
		return err
	}
	if err := v.files.remove(from); err != nil {
		return err
	}
	if _, err := v.put(target, content); err != nil {
		return err
	}
	v.feed.move(from, target)
	v.rescan(from, target)
	return nil
}

func isInside(filePath string) bool {
	return !strings.HasPrefix(filePath, "/") && path.Clean(filePath) == filePath && !pathscope.IsEscape(filePath)
}
