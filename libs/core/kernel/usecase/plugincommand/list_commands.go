package plugincommand

import (
	"github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/commandrun"
	"github.com/jiva-studio/numen/libs/core/kernel/port/contenttypeport"
)

// ListedCommand is a command of an enabled plugin with its item sources.
type ListedCommand struct {
	plugin.CommandEntry
	HasItems         bool
	CanListFileItems bool
}

// CommandList is everything a window shows of the commands the enabled plugins declare.
type CommandList struct {
	Commands               []ListedCommand
	Slots                  []plugin.SlotEntry
	SlotPoints             []plugin.SlotPointEntry
	Keybindings            []plugin.KeybindingEntry
	Handlers               []ListedCommand
	ContentTypeByExtension map[string]string
}

// ListCommands lists the commands, slots, keybindings and handlers of shared commands of the enabled
// plugins, with the content type of each file extension.
type ListCommands struct {
	list  List
	types ContentTypes
}

// NewListCommands makes the scenario that lists the commands of the list, with the content type of each
// extension the table registers.
func NewListCommands(list List, types contenttypeport.ContentTypeTable) ListCommands {
	return ListCommands{list: list, types: ContentTypes{types: types}}
}

// Execute lists every command whichever part of the plugin runs it.
func (u ListCommands) Execute() CommandList {
	return CommandList{
		Commands:               u.mark(u.list.ExecuteAll()),
		Slots:                  u.list.ExecuteSlots(),
		SlotPoints:             u.list.ExecuteSlotPoints(),
		Keybindings:            u.list.ExecuteKeybindings(),
		Handlers:               u.mark(u.list.ExecuteHandlers()),
		ContentTypeByExtension: u.types.Execute(),
	}
}

func (u ListCommands) mark(entries []plugin.CommandEntry) []ListedCommand {
	out := make([]ListedCommand, 0, len(entries))
	for _, one := range entries {
		out = append(out, ListedCommand{
			CommandEntry: one, HasItems: commandrun.HasItems(u.list.conditions, one.Command),
			CanListFileItems: u.list.canListFileItems(one),
		})
	}
	return out
}
