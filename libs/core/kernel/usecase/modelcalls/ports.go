package modelcalls

import (
	"context"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/connection"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/modelcall"
	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
)

// ReportSetAside tells the person that a connection was set aside for a reason and a row after it answered.
type ReportSetAside func(setAside connection.SetAside)

// ListRowOptions returns the values a row field of a connection can take, as its provider lists them for the
// options of the row and the operations of its setting.
type ListRowOptions func(ctx context.Context, connectionID, field string, options map[string]string, operations []string) ([]modelcall.Option, error)

// OperationTitles names the operations of the connection types in words a person reads.
type OperationTitles interface {
	// ListOperationTitles returns one title for each operation an enabled plugin titles: the first
	// declaration of the name in the order of the plugin ids.
	ListOperationTitles() []manifest.Operation
}

// AudioRoutes routes an audio session to the plugin of the row a call that names the session goes to.
type AudioRoutes interface {
	// Route routes the session to the plugin, in place of the one before, or fails with audio.ErrNoSession.
	Route(id, pluginID string) error
	// Drop forgets the session once the call that names it ends.
	Drop(id string)
}
