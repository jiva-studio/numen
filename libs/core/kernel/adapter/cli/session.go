package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/window"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/indexing"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/operationresult"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/run"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/search"
	searchqueryusecase "github.com/jiva-studio/numen/libs/core/kernel/usecase/searchquery"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/vault"

	vaultdomain "github.com/jiva-studio/numen/libs/core/kernel/domain/vault"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/note/query"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/vault/registry"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

// Locations are the paths a user may set for this installation, as typed. An
// empty value selects the platform default.
type Locations struct {
	Index      string
	Registry   string
	ServiceDir string
	SafeMode   bool
	Socket     string
}

// Session is the installation one run of the terminal works with. A command opens only its own machinery
// through it: listing vaults opens no index, and a search opens no provider that fills one. OpenIndexed opens
// the index and everything a command opens is closed by Close, once, when the run ends. Close returns what
// the background work of the run reported as failed, one line each, and the failure to close.
type Session struct {
	open  Openers
	tasks *run.Tasks
	close func() error
}

// Openers are what the commands of one run open, each when a command first needs it. Serve opens a vault as the
// window opens it, with no window, and Socket is where serve answers. FindServicePlugin
// names the plugin that serves a service, and Chat is the shape of the operation chat asks.
type Openers struct {
	OpenVaults        func() (Vaults, error)
	OpenIndexed       func(ctx context.Context, options IndexOptions) (IndexRun, error)
	GetPluginCommands func() PluginCommands
	OpenIdentity      func() (Identity, error)
	Serve             func(ctx context.Context, v domain.Vault, out io.Writer) (LiveVault, error)
	Socket            string
	FindServicePlugin func(service string) (pluginID string, found bool)
	Chat              Chat
}

// NewSession takes openers with no nil function and no nil tasks, the list the background work of the run reports into: the
// methods of Session use them without a check.
func NewSession(open Openers, tasks *run.Tasks, closeRun func() error) Session {
	return Session{open: open, tasks: tasks, close: closeRun}
}

func (s Session) OpenVaults() (Vaults, error) { return s.open.OpenVaults() }

func (s Session) OpenIndexed(ctx context.Context, options IndexOptions) (IndexRun, error) {
	return s.open.OpenIndexed(ctx, options)
}

func (s Session) GetPluginCommands() PluginCommands { return s.open.GetPluginCommands() }

func (s Session) OpenIdentity() (Identity, error) { return s.open.OpenIdentity() }

func (s Session) Serve(ctx context.Context, v domain.Vault, out io.Writer) (LiveVault, error) {
	return s.open.Serve(ctx, v, out)
}

func (s Session) GetSocket() string { return s.open.Socket }

func (s Session) FindServicePlugin(service string) (string, bool) {
	return s.open.FindServicePlugin(service)
}

func (s Session) GetChat() Chat { return s.open.Chat }

func (s Session) Close() (failures []string, err error) {
	err = s.close()
	return formatTaskFailures(s.tasks.List(), s.open.GetPluginCommands), err
}

// IndexOptions say how the index of a run is used: whether a scan reads every file again, and where the search
// reports that it runs on words alone.
type IndexOptions struct {
	Rebuild      bool
	ErrorHandler window.ErrorHandler
}

// IndexRun is what the commands that read or change the index work through, over the one index a run opened.
type IndexRun struct {
	Changes          VaultChanges
	Scan             Scan
	Search           Search
	Links            query.ShowLinksByName
	Problems         vault.GetProblemsByName
	Query            searchqueryusecase.FindSearchResultsByName
	OperationResults *operationresult.ClearOperationResults
}

// VaultChanges is the commands that rename, unregister or erase a vault named on the command line.
type VaultChanges struct {
	Rename     vault.RenameByName
	Unregister vault.UnregisterByName
	Erase      vault.EraseByName
}

// Vaults is what the vault commands that touch the list alone operate on: the use cases over the list this
// installation keeps.
type Vaults struct {
	Add        vault.Add
	Known      registry.GetKnownVaults
	RecordOpen vault.RecordOpenByName
	Show       registry.GetVaultToShow
}

func formatVaultError(err error) error {
	if unknown, ok := errors.AsType[*vaultdomain.UnknownError](err); ok {
		return fmt.Errorf("%w — add it with: numen vault add %s", err, unknown.Name)
	}
	if lookup, ok := errors.AsType[*vaultdomain.LookupError](err); ok {
		return fmt.Errorf("%w — add it with: numen vault add %s", err, lookup.Name)
	}
	return err
}

// Scan is one vault made searchable.
type Scan struct {
	Scan indexing.ScanVault
	Now  func() time.Time
}

// Search is one question answered.
type Search struct {
	Search search.Search
	Words  error
}
