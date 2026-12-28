package connection

import (
	"github.com/jiva-studio/numen/libs/core/kernel/domain/connection"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
)

// Repository is the ordered list of connections kept in the settings file.
type Repository interface {
	// ListConnections returns the valid connections in list order.
	ListConnections() ([]connection.Connection, error)
	// ChangeConnections reads the list, applies change and writes the result as one step. Nothing is
	// written when change fails or leaves the list as it was.
	ChangeConnections(change func([]connection.Connection) ([]connection.Connection, error)) error
}

// Uses connects a connection to the settings of rows that name it, and lists the plugins whose grants reach it.
type Uses interface {
	// ListUses returns the settings of rows in force that name the connection, one for each plugin and
	// operation, in the order of the plugin ids.
	ListUses(connectionID string) ([]connection.Use, error)
	// RemoveRows writes the settings of rows without the rows that name the connection.
	RemoveRows(connectionID string) error
	// ListPlugins returns the plugins in force, in the order of the plugin ids.
	ListPlugins() []plugin.Info
}

// RowSettings reads the settings of rows of the plugins.
type RowSettings interface {
	// ReadRowSetting returns the setting of rows of the plugin for an operation, with the rows that name an
	// existing connection. A plugin with no such setting shown has no row and does not discover, whatever
	// it is granted.
	ReadRowSetting(pluginID, operation string) (connection.RowSetting, error)
}

// OperationTitles names the operations of the connection types in words a person reads.
type OperationTitles interface {
	// ListOperationTitles returns one title for each operation an enabled plugin titles: the first
	// declaration of the name in the order of the plugin ids.
	ListOperationTitles() []manifest.Operation
	// GetEnglishOperationTitle returns the English title of the operation, and its name where no enabled plugin
	// titles it.
	GetEnglishOperationTitle(operation string) string
}
