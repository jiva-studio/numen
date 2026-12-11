package file

import (
	"context"

	"github.com/jiva-studio/numen/libs/shared/note/domain"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/frontmatter"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	"github.com/jiva-studio/numen/libs/core/kernel/port/contenttypeport"
	"github.com/jiva-studio/numen/libs/core/kernel/port/pluginport"
	"github.com/jiva-studio/numen/libs/core/kernel/port/windowport"
)

// PluginTabKinds lists the tab kinds declared by enabled plugins.
type PluginTabKinds interface {
	ListTabKinds() []plugin.TabKindEntry
}

// FolderContents is what a folder holds and the kind of tab each of its notes opens in.
type FolderContents struct {
	Folder
	TabKinds map[string]string
}

// ListFolder lists what a folder holds with the kind of tab each note in it opens in.
type ListFolder struct {
	entries  *GetFolderEntries
	tabKinds windowport.TabKinds
}

func NewListFolder(entries *GetFolderEntries, tabKinds windowport.TabKinds) *ListFolder {
	return &ListFolder{entries: entries, tabKinds: tabKinds}
}

func (u *ListFolder) Execute(ctx context.Context, v domain.Vault, path string) (FolderContents, error) {
	folder, err := u.entries.Execute(ctx, v, path)
	if err != nil {
		return FolderContents{}, err
	}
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
	kinds   *GetFileKinds
	choice  *plugin.TabKindChoice
	entries PluginTabKinds
	types   contenttypeport.ContentTypeTable
	config  pluginport.WhenConfig
}

// NewListFileKinds creates a use case that lists file kinds and chooses their tab kinds.
func NewListFileKinds(
	kinds *GetFileKinds,
	choice *plugin.TabKindChoice,
	entries PluginTabKinds,
	types contenttypeport.ContentTypeTable,
	config pluginport.WhenConfig,
) *ListFileKinds {
	return &ListFileKinds{
		kinds:   kinds,
		choice:  choice,
		entries: entries,
		types:   types,
		config:  config,
	}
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
	return FolderContents{Folder: folder, TabKinds: u.choose(heads)}, nil
}

func (u *ListFileKinds) choose(heads map[string]frontmatter.Head) map[string]string {
	if len(heads) == 0 {
		return map[string]string{}
	}
	kinds := u.entries.ListTabKinds()
	if len(kinds) == 0 {
		return map[string]string{}
	}
	contentTypes := make(map[string]domain.ContentType, len(heads))
	for path := range heads {
		contentTypes[path] = u.types.GetContentType(path)
	}
	var config map[string]any
	if u.config != nil && u.choice.HasConfigCondition(kinds) {
		config = u.config.GetWhenConfig()
	}
	return u.choice.ChooseMany(kinds, contentTypes, config, heads)
}
