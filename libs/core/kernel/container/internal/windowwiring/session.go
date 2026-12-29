package windowwiring

import (
	"context"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/window/editor"
	"github.com/jiva-studio/numen/libs/core/kernel/container/internal/vaultwiring"
	"github.com/jiva-studio/numen/libs/core/kernel/port/vaultport"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/indexing"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/vault"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/windowsession"
)

// windowParts are what the use cases of one window are built over besides its state.
type windowParts struct {
	lookup    vaultport.VaultLookup
	indexer   *indexing.Worker
	embedding *indexing.EmbeddingSetup

	recordOpen    vaultport.VaultRecorder
	importFiles   vault.Import
	diagnostics   *windowsession.Diagnostics
	embedderError error
	closeEmbedder func() error
	closeIndex    func() error
	closers       []windowsession.CloseFunc
	leaving       []windowsession.CloseFunc
	shouldRebuild bool
}

// windowCases are the use cases that run a window from its start to its close.
type windowCases struct {
	start      windowsession.StartWindow
	show       windowsession.ShowVault
	openPlugin windowsession.OpenPluginVault
	shutdown   windowShutdown
}

// windowShutdown are the use cases that flush and close a window.
type windowShutdown struct {
	flush         windowsession.FlushPending
	flushKeepOpen windowsession.FlushKeepOpen
	close         windowsession.CloseWindow
}

// windowTools are the use cases a window offers beside its lifecycle.
type windowTools struct {
	importFiles vault.ImportFiles
	showTab     windowsession.ShowTab
}

// windowSession is the use cases of the lifecycle of a window, the ones beside it, and the switch a person
// shows another vault through.
type windowSession struct {
	cases windowCases
	tools windowTools
	open  *windowsession.OpenVault
}

func newWindowSession(
	parts windowParts, pluginVault windowsession.PluginVaultPath, runner *windowsession.PassRunner, vaultDeps vaultwiring.Parts, state *editor.Session, page *editor.PageAccess,
) windowSession {
	identity := windowsession.NewCheckIdentity(vaultwiring.CreateIdentity(vaultDeps.Options))
	session := windowsession.NewSession(&state.Runtime, parts.recordOpen, parts.diagnostics, parts.embedderError, runner)
	guard := &windowsession.Guard{}
	flush := windowsession.NewPageFlush(page.Window, page.Writes)
	closes := &windowsession.CloseRequests{}
	rebuild := windowsession.NewRebuildSession(guard, session)
	show := windowsession.NewShowVault(guard, session, identity, flush, &state.Notices.ChangeEvents)
	follow := windowsession.NewModelFollow(parts.embedding, parts.indexer, &state.Runtime, rebuild)
	switching := windowsession.NewSwitchVault(show, pluginVault, &state.Tabs, state.ShowOpenTabs)
	closers := make([]windowsession.CloseFunc, 0, len(parts.closers)+3)
	closers = append(closers, parts.closers...)
	closers = append(closers,
		page.Media.ClosePlaying,
		func(context.Context) error { return parts.closeEmbedder() },
		func(context.Context) error { return parts.closeIndex() },
	)
	return windowSession{
		cases: windowCases{
			start:      windowsession.NewStartWindow(parts.diagnostics, parts.embedderError, follow, session, parts.shouldRebuild),
			show:       show,
			openPlugin: windowsession.NewOpenPluginVault(guard, parts.lookup, identity, page.Window, switching),
			shutdown: windowShutdown{
				flush:         windowsession.NewFlushPending(guard, flush, closes),
				flushKeepOpen: windowsession.NewFlushKeepOpen(guard, flush, closes),
				close:         windowsession.NewCloseWindow(page.Gate, session, closers...).WithLeaving(parts.leaving...),
			},
		},
		tools: windowTools{
			importFiles: vault.NewImportFiles(
				parts.importFiles, page.Writes, page.Window, &state.Notices.ChangeEvents,
			),
			showTab: windowsession.NewShowTab(&state.Tabs, &state.Notices.TabIDs, 0),
		},
		open: windowsession.NewOpenVault(parts.lookup, switching),
	}
}
