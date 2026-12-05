package file

import (
	"context"

	"github.com/jiva-studio/numen/libs/shared/note/domain"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/frontmatter"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	"github.com/jiva-studio/numen/libs/core/kernel/port/windowport"
)

// FolderContents is what a folder holds and the kind of tab each of its notes opens in.
type FolderContents struct {
	Folder
	TabKinds map[string]string
}

// ListFolder lists what a folder holds with the kind of tab each note in it opens in.
type ListFolder struct {
	entries  *GetFolderEntries
	tabKinds windowport.TabKinds
	isServed func(provider string) bool
}

func NewListFolder(entries *GetFolderEntries, tabKinds windowport.TabKinds) *ListFolder {
	return &ListFolder{entries: entries, tabKinds: tabKinds}
}

// WithServing returns the use case that lists a file as absent only while isServed says its provider can fill it.
// A file whose provider cannot is listed with no absent mark and no provider: nothing offers to fetch its bytes.
func (u *ListFolder) WithServing(isServed func(provider string) bool) *ListFolder {
	copied := *u
	copied.isServed = isServed
	return &copied
}

func (u *ListFolder) Execute(ctx context.Context, v domain.Vault, path string) (FolderContents, error) {
	folder, err := u.entries.Execute(ctx, v, path)
	if err != nil {
		return FolderContents{}, err
	}
	folder.Entries = u.dropUnservedMarks(folder.Entries)
	var notes []string
	for _, one := range folder.Entries {
		if one.Kind == domain.KindNote {
			notes = append(notes, one.Path)
		}
	}
	kinds, err := u.tabKinds.ListTabKinds(ctx, v, notes)
	if err != nil {
		return FolderContents{}, err
	}
	return FolderContents{Folder: folder, TabKinds: kinds}, nil
}

// ListFileKinds lists what the vault holds at some paths with the kind of tab each note opens in.
type ListFileKinds struct {
	kinds  *GetFileKinds
	choice *plugin.TabKindChoice
}

func NewListFileKinds(kinds *GetFileKinds, choice *plugin.TabKindChoice) *ListFileKinds {
	return &ListFileKinds{kinds: kinds, choice: choice}
}

// Execute lists the files at the paths in the order given.
func (u *ListFileKinds) Execute(ctx context.Context, v domain.Vault, paths []string) (FolderContents, error) {
	folder, err := u.kinds.Execute(ctx, v, paths)
	if err != nil {
		return FolderContents{}, err
	}
	heads := make(map[string]frontmatter.Head, len(folder.Properties))
	for path, properties := range folder.Properties {
		heads[path] = frontmatter.Head{Type: folder.Types[path], Values: properties}
	}
	return FolderContents{Folder: folder, TabKinds: u.choice.ChooseMany(heads)}, nil
}

func (u *ListFolder) dropUnservedMarks(entries []domain.Entry) []domain.Entry {
	if u.isServed == nil {
		return entries
	}
	marked := make([]domain.Entry, len(entries))
	copy(marked, entries)
	for i, one := range marked {
		if one.IsAbsent && !u.isServed(one.Provider) {
			marked[i].IsAbsent, marked[i].Provider = false, ""
		}
	}
	return marked
}
