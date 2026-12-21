package history

import (
	"context"
	"fmt"

	"github.com/jiva-studio/numen/libs/shared/note/domain"

	historydomain "github.com/jiva-studio/numen/libs/core/kernel/domain/history"
)

// Changes lists the entries of the history of a vault.
type Changes interface {
	// ListChanges returns the entries of the vault the query keeps, newest first.
	ListChanges(ctx context.Context, vaultID domain.VaultID, q historydomain.Query) ([]historydomain.Entry, error)
}

// PluginNames returns the name of the plugin with the id, as its manifest gives it, or the id of a plugin the core
// does not know.
type PluginNames func(pluginID string) string

// ListedChange is an entry of the history with the name of the plugin that made it, empty for the person.
type ListedChange struct {
	Entry      historydomain.Entry
	CallerName string
}

// ListChanges lists the writes made to a vault through the core, newest first, a page at a time, each with the
// name of the plugin that made it. The history of a vault taken off the list stays and is listed.
type ListChanges struct {
	changes Changes
	names   PluginNames
}

// NewListChanges returns the use case over the entries of the history and the names of the plugins.
func NewListChanges(changes Changes, names PluginNames) *ListChanges {
	return &ListChanges{changes: changes, names: names}
}

// Execute returns the page of entries of the vault the query keeps.
func (u *ListChanges) Execute(ctx context.Context, vaultID domain.VaultID, q historydomain.Query) ([]ListedChange, error) {
	entries, err := u.changes.ListChanges(ctx, vaultID, q)
	if err != nil {
		return nil, fmt.Errorf("list the changes of %s: %w", vaultID, err)
	}
	listed := make([]ListedChange, 0, len(entries))
	for _, e := range entries {
		change := ListedChange{Entry: e}
		if e.Caller != "" {
			change.CallerName = u.names(e.Caller)
		}
		listed = append(listed, change)
	}
	return listed, nil
}
