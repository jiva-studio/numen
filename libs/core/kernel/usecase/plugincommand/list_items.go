package plugincommand

import (
	"cmp"
	"context"
	"fmt"
	"strconv"
	"sync"

	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
	"github.com/jiva-studio/numen/libs/shared/note/domain"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/text"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/commandrun"
)

// CommandID names a command of a plugin; the application commands have no plugin.
type CommandID struct {
	PluginID string
	Command  string
}

// Item is one thing a command with items runs over. PluginID names the plugin whose locale files Title belongs
// to. Params are the values of Title and Detail where they are keys.
type Item struct {
	ID       string
	PluginID string
	Title    string
	Params   map[string]string
	Detail   string
}

// ItemList is the items one command offers, or why they cannot be listed.
type ItemList struct {
	CommandID
	Items          []Item
	HasDefaultItem bool
	Err            error
}

// FileItems lists a backend handler's items. Nil items mean it provides no list.
type FileItems interface {
	ListFileItems(ctx context.Context, pluginID, command, path string) ([]plugin.CommandItem, error)
}

// ListItems lists the items each command offers over a file.
type ListItems struct {
	list     List
	versions VersionItems
	run      Runner
	backend  FileItems
}

// NewListItems lists text versions and items offered by backend file handlers.
func NewListItems(list List, versions VersionItems, run Runner, backend FileItems) ListItems {
	if versions == nil {
		versions = noVersions{}
	}
	return ListItems{list: list, versions: versions, run: run, backend: backend}
}

const fileItemConcurrency = 4

// Execute lists the items each command offers over the path, one list per command in the order given:
// the text versions of the file or the items its backend provides. A command that is
// unknown, or whose items cannot be listed, has a list with the error.
func (u ListItems) Execute(ctx context.Context, v domain.Vault, path string, commands []CommandID) []ItemList {
	lists := make([]ItemList, len(commands))
	var reads sync.WaitGroup
	slots := make(chan struct{}, fileItemConcurrency)
	for i, one := range commands {
		local, backend := u.getItemList(ctx, v, path, one)
		if backend == nil {
			local.CommandID = one
			lists[i] = local
			continue
		}
		slots <- struct{}{}
		reads.Go(func() {
			defer func() { <-slots }()
			list := u.listFileItems(ctx, *backend, path)
			list.CommandID = one
			lists[i] = list
		})
	}
	reads.Wait()
	return lists
}

func (u ListItems) getItemList(ctx context.Context, v domain.Vault, path string, id CommandID) (ItemList, *plugin.CommandEntry) {
	if isDeleteText(id.PluginID, id.Command) {
		return u.newList(u.listEveryVersion(ctx, v, path)), nil
	}
	entry, found := findEntry(u.list, id.PluginID, id.Command)
	if !found {
		return ItemList{Err: fmt.Errorf("%w: %s of %s", plugin.ErrUnknownCommand, id.Command, id.PluginID)}, nil
	}
	if commandrun.HasItems(u.list.conditions, entry.Command) {
		return u.newList(u.versions.ListVersionItems(ctx, v, path, entry)), nil
	}
	if u.backend == nil || path == "" || !u.list.canListFileItems(entry) || !u.run.IsAvailable(ctx, v, entry, path) {
		return ItemList{}, nil
	}
	return ItemList{}, &entry
}

func (u List) canListFileItems(entry plugin.CommandEntry) bool {
	return manifest.IsSharedCommand(entry.Command.ID) &&
		!commandrun.HasItems(u.conditions, entry.Command) &&
		u.HasTargetVariable(entry.Command) &&
		u.commands.GetParts(entry.PluginID).HasBackend
}

func (u ListItems) listFileItems(ctx context.Context, entry plugin.CommandEntry, path string) ItemList {
	listed, err := u.backend.ListFileItems(ctx, entry.PluginID, entry.Command.ID, path)
	if err != nil {
		return ItemList{Err: err}
	}
	if listed == nil {
		return ItemList{HasDefaultItem: true}
	}
	items := make([]Item, 0, len(listed))
	parts := u.list.commands.GetParts(entry.PluginID)
	for _, one := range listed {
		items = append(items, Item{ID: one.ID, PluginID: entry.PluginID, Title: one.Title, Params: one.Params, Detail: parts.Name})
	}
	return ItemList{Items: items}
}

func (u ListItems) listEveryVersion(ctx context.Context, v domain.Vault, path string) ([]text.VersionItem, error) {
	return u.versions.ListEveryVersion(ctx, v, path)
}

func (u ListItems) newList(versions []text.VersionItem, err error) ItemList {
	if err != nil {
		return ItemList{Err: err}
	}
	items := make([]Item, 0, len(versions))
	for _, one := range versions {
		items = append(items, newVersionItem(one, u.list.commands.GetParts(one.PluginID)))
	}
	return ItemList{Items: items}
}

const (
	paramTitle = "title"
	paramMaker = "maker"
	paramDate  = "date"
)

func newVersionItem(item text.VersionItem, parts plugin.Parts) Item {
	params := map[string]string{paramTitle: getKindTitle(item.Kind, parts), paramMaker: cmp.Or(parts.Name, item.PluginID)}
	if !item.CreateTime.IsZero() {
		params[paramDate] = strconv.FormatInt(item.CreateTime.UnixMilli(), 10)
	}
	return Item{
		ID: string(item.Version), PluginID: item.PluginID, Params: params,
		Title: getVersionTitle(item, params[paramTitle]), Detail: getVersionDetail(item, params[paramMaker]),
	}
}

func getKindTitle(kind string, parts plugin.Parts) string {
	if declared, ok := parts.TextKinds[kind]; ok {
		return declared
	}
	return kind
}

func getVersionTitle(item text.VersionItem, title string) string {
	switch {
	case title == "" && item.IsLive:
		return "version.textCurrent"
	case title == "":
		return "version.text"
	case item.IsLive:
		return "version.current"
	}
	return title
}

func getVersionDetail(item text.VersionItem, maker string) string {
	switch {
	case item.CreateTime.IsZero():
		return maker
	case maker == "":
		return "version.date"
	}
	return "version.makerAndDate"
}
