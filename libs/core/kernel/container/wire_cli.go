package container

import (
	"context"
	"errors"
	"fmt"
	"io"
	"slices"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/cli"
	"github.com/jiva-studio/numen/libs/core/kernel/container/internal/connectionwiring"
	"github.com/jiva-studio/numen/libs/core/kernel/container/internal/searchwiring"
	"github.com/jiva-studio/numen/libs/core/kernel/container/internal/settingswiring"
	"github.com/jiva-studio/numen/libs/core/kernel/container/internal/vaultwiring"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/window"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/appstate"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/history"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/indexing"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/modelcalls"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/note/query"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/operationresult"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/plugincommand"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/run"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/textversion"

	searchusecase "github.com/jiva-studio/numen/libs/core/kernel/usecase/search"

	searchqueryusecase "github.com/jiva-studio/numen/libs/core/kernel/usecase/searchquery"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/vault"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/vault/registry"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

// cliRun is what the parts of one run of the command line share: the one list of tasks the plugin work of
// the run reports into, and what Close closes.
type cliRun struct {
	tasks   *run.Tasks
	closers []func() error
}

// OpenCLI returns the session of one run of the command line over the installation c describes. It opens
// nothing: each command opens what it works over, and Close closes it.
func OpenCLI(
	c Config, exec *PluginExecution, prefs *PluginPreferences, endpoints *PluginEndpoints, res *Resources, chat cli.Chat,
) cli.Session {
	exec = getPluginExecution(exec)
	endpoints = getPluginEndpoints(endpoints)
	r := &cliRun{tasks: run.NewTasks()}
	return cli.NewSession(cli.Openers{
		OpenVaults: func() (cli.Vaults, error) {
			_, _, v := buildVaultSearch(c, exec, prefs, res, nil)
			return openCLIVaults(v)
		},
		OpenIndexed: func(ctx context.Context, options cli.IndexOptions) (cli.IndexRun, error) {
			config := c
			config.ShouldRebuildIndex = options.Rebuild
			install := newPluginInstall(config, prefs, endpoints, res)
			settingsDeps, plan, vaultDeps := buildVaultSearch(config, exec, prefs, res, nil)
			ports, db, err := config.openRegistryIndex(res, ctx)
			if err != nil {
				return cli.IndexRun{}, err
			}
			plan.PluginReader = getPluginReader(install.Endpoints)
			plan, vaultDeps = recordHistory(plan, vaultDeps, db, settingswiring.NewHistoryLimits(settingsDeps, config.HistorySize))
			openSource := newSourceBinding(exec, config.SafeMode, install.Endpoints, res, settingsDeps.HandleError)
			index := newCLIIndex(r, db, closeAfterPlugins(ctx, exec.Watch, db.Close), options.ErrorHandler, newCLIPluginWork(install, exec, r), openSource)
			index.workers = config.machine.ResolvedCompute.Workers
			prepare := newCLIPreparations(index, install, exec, settingsDeps, plan, vaultDeps)
			return newCLIIndexed(ports, db, vaultDeps, prepare, run.NewConnectionNoticeTasks(r.tasks).Execute), nil
		},
		GetPluginCommands: func() cli.PluginCommands {
			install := newPluginInstall(c, prefs, endpoints, res)
			settingsDeps, _, vaultDeps := buildVaultSearch(c, exec, prefs, res, nil)
			commands := newPluginCommands(settingswiring.GetWhenConfig(settingsDeps, exec.Runtime.Listing), vaultDeps, exec, nil)
			plugins := getRunningExecution(exec, c.SafeMode).Runtime.Listing
			return getCLIPluginCommands(commands, newCLIPluginWork(install, exec, r), plugins, vaultDeps, settingswiring.NewHistoryLimits(settingsDeps, c.HistorySize))
		},
		OpenIdentity: func() (cli.Identity, error) {
			_, _, vaultDeps := buildVaultSearch(c, exec, prefs, res, nil)
			return openCLIIdentity(newPluginInstall(c, prefs, endpoints, res), vaultDeps, res)
		},
		Serve: func(ctx context.Context, v domain.Vault, out io.Writer) (cli.LiveVault, error) {
			opened, err := c.OpenEditor(exec, prefs, endpoints, res, ctx, WindowRequest{Vault: v, Out: out})
			if err != nil {
				return cli.LiveVault{}, err
			}
			return cli.LiveVault{NewHandler: opened.NewHandler, Close: closeAfterPlugins(ctx, exec.Watch, opened.Close)}, nil
		},
		Socket: c.SocketPath,
		FindServicePlugin: func(service string) (string, bool) {
			return findServicePlugin(getRunningExecution(exec, c.SafeMode), service)
		},
		Chat: chat,
	},
		r.tasks,
		func() error { return closeCLI(r) },
	)
}

func openCLIVaults(vaultDeps vaultwiring.Parts) (cli.Vaults, error) {
	ports, err := vaultwiring.OpenRegistry(vaultDeps.RegistryPath)
	if err != nil {
		return cli.Vaults{}, err
	}
	return cli.Vaults{
		Add:        vaultwiring.NewAddVault(vaultwiring.CreateIdentity(vaultDeps.Options), vaultDeps.Clock, ports),
		Known:      registry.NewGetKnownVaults(ports.Vaults, ports.Last, vaultDeps.Readers),
		RecordOpen: vault.NewRecordOpenByName(ports.Lookup, vault.NewRecordOpen(ports.Recorder)),
		Show:       registry.NewGetVaultToShow(ports.Lookup, ports.Vaults, ports.Last),
	}, nil
}

// cliPluginWork readies the plugins to work on a vault; watch stops them.
type cliPluginWork struct {
	open  func(vaultwiring.Parts, *vaultwiring.Index, domain.Vault) (*run.PluginWork, error)
	watch PluginWatch
}

func newCLIPluginWork(install pluginInstall, exec *PluginExecution, r *cliRun) cliPluginWork {
	open := func(vaultDeps vaultwiring.Parts, db *vaultwiring.Index, v domain.Vault) (*run.PluginWork, error) {
		exec.Runtime.pluginBinding.SetVaultPath(v.Path)
		hooks := pluginVaultHooks{ListPlugins: exec.Runtime.Listing.ListPlugins, WakePlugins: getFileWake(exec)}
		if err := installCurrentVault(install, vaultDeps, db, v, hooks); err != nil {
			return nil, err
		}
		work := openPluginWork(install, exec, r.tasks)
		vaultwiring.SetPluginTexts(install.Endpoints.lender, vaultDeps.TextVersions)
		return work, nil
	}
	return cliPluginWork{open: open, watch: exec.Watch}
}

type cliIndex struct {
	openSource vaultwiring.SourceOpener
	workers    int
	openWork   cliPluginWork
	closers    *[]func() error
	db         *vaultwiring.Index
	report     window.ErrorHandler
}

func newCLIIndex(r *cliRun, db *vaultwiring.Index, closeIndex func() error, report window.ErrorHandler, openWork cliPluginWork, openSource vaultwiring.SourceOpener) cliIndex {
	r.closers = append(r.closers, closeIndex)
	return cliIndex{
		db: db, report: report, openWork: openWork, openSource: openSource,
		closers: &r.closers,
	}
}

type cliPreparations struct {
	scan   func(context.Context, domain.Vault) (indexing.ReadWholeVault, error)
	search func(context.Context, domain.Vault) (searchusecase.Search, error)
	query  func(context.Context, domain.Vault, modelcalls.ReportSetAside) (*searchqueryusecase.FindSearchResults, error)
}

func newCLIPreparations(index cliIndex, install pluginInstall, exec *PluginExecution, settingsDeps settingswiring.Parts, plan vaultwiring.IndexPlan, vaultDeps vaultwiring.Parts) cliPreparations {
	plugins := getRunningExecution(exec, install.SafeMode).Runtime.Listing
	db := index.db
	prepareScan := func(ctx context.Context, v domain.Vault) (indexing.ReadWholeVault, error) {
		ranking, storage := openIndexedVault(plan, vaultDeps, db, plugins)
		return prepareCLIScan(index, ctx, v, ranking, storage)
	}
	prepareSearch := func(ctx context.Context, v domain.Vault) (searchusecase.Search, error) {
		ranking, storage := openIndexedVault(plan, vaultDeps, db, plugins)
		return prepareCLISearch(index, ctx, v, ranking, storage)
	}
	prepareQuery := func(ctx context.Context, v domain.Vault, notices modelcalls.ReportSetAside) (*searchqueryusecase.FindSearchResults, error) {
		ranking, storage := openIndexedVault(plan, vaultDeps, db, plugins)
		embedder, err := openCLISearchSource(index, ctx, v, storage)
		if err != nil {
			return nil, err
		}
		connectionwiring.SetModelCalls(getConnectionPlugins(install, exec), settingsDeps, storage, notices)
		reports := queryReports{reportSettingsError: index.report, reportFloorError: index.report}
		return newFindSearchResults(openQueryPorts(install, exec, settingsDeps, storage), settingsDeps, vaultwiring.NewTextSearch(ranking, index.workers), db, embedder, reports), nil
	}
	return cliPreparations{scan: prepareScan, search: prepareSearch, query: prepareQuery}
}

func newCLIIndexed(ports registry.Ports, db *vaultwiring.Index, vaultDeps vaultwiring.Parts, prepare cliPreparations, notices modelcalls.ReportSetAside) cli.IndexRun {
	find := ports.Lookup
	change := vaultwiring.CreateVaultUseCases(vaultDeps, vaultwiring.CreateTrash(vaultDeps.Clock), ports, db).Change
	return cli.IndexRun{
		Changes: cli.VaultChanges{
			Rename:     vault.NewRenameByName(find, change.Rename),
			Unregister: vault.NewUnregisterByName(find, change.Unregister),
			Erase:      vault.NewEraseByName(find, change.Erase),
		},
		Scan: cli.Scan{
			Scan: indexing.NewScanVault(indexing.NewReadWholeVaultByName(find, prepare.scan), db.Notes().Queries()),
			Now:  vaultDeps.Clock.Now,
		},
		Search:   cli.Search{Search: searchusecase.NewByName(find, prepare.search)},
		Links:    query.NewShowLinksByName(find, vaultwiring.CreateQueryUseCases(db).Refer.Links),
		Problems: vault.NewGetProblemsByName(find, vaultwiring.GetProblems(db.Notes().Problems())),
		Query: searchqueryusecase.NewFindSearchResultsByName(find, func(ctx context.Context, v domain.Vault) (*searchqueryusecase.FindSearchResults, error) {
			return prepare.query(ctx, v, notices)
		}),
		OperationResults: operationresult.NewClearOperationResults(db.Vaults().GetOperationResults(operationResultRows)),
	}
}

func prepareCLIScan(i cliIndex, ctx context.Context, v domain.Vault, plan vaultwiring.IndexPlan, vaultDeps vaultwiring.Parts) (indexing.ReadWholeVault, error) {
	if _, err := i.openWork.open(vaultDeps, i.db, v); err != nil {
		return indexing.ReadWholeVault{}, err
	}
	embedder, why := openCLIEmbedder(i.closers, i.openSource, ctx)
	read, err := vaultwiring.ReadWholeVault(plan, i.db, embedder.SearchSource, v, vaultwiring.CreateRefresh(vaultDeps, i.db, i.db.Notes().Repository()))
	if err != nil {
		return indexing.ReadWholeVault{}, err
	}
	read.Unembedded = why
	return read, nil
}

func prepareCLISearch(i cliIndex, ctx context.Context, v domain.Vault, plan vaultwiring.IndexPlan, vaultDeps vaultwiring.Parts) (searchusecase.Search, error) {
	embedder, err := openCLISearchSource(i, ctx, v, vaultDeps)
	if err != nil {
		return searchusecase.Search{}, err
	}
	return searchwiring.NewSearch(vaultwiring.NewTextSearch(plan, i.workers), i.db, embedder.SearchSource, searchusecase.SourceStatus{ReportFailure: i.report}), nil
}

func openCLISearchSource(i cliIndex, ctx context.Context, v domain.Vault, vaultDeps vaultwiring.Parts) (vaultwiring.SourceAccess, error) {
	if _, err := i.openWork.open(vaultDeps, i.db, v); err != nil {
		return vaultwiring.SourceAccess{}, err
	}
	embedder, why := openCLIEmbedder(i.closers, i.openSource, ctx)
	reportError(i.report, why)
	return embedder, nil
}

func reportError(errorHandler window.ErrorHandler, err error) {
	if err != nil && errorHandler != nil {
		errorHandler(err)
	}
}

func openCLIEmbedder(closers *[]func() error, openSource vaultwiring.SourceOpener, ctx context.Context) (vaultwiring.SourceAccess, error) {
	embedder, closeEmbedder, why := openSource(ctx, false)
	if closeEmbedder != nil {
		*closers = append(*closers, closeEmbedder)
	}
	return vaultwiring.GetSourceAccess(embedder), why
}

func getCLIPluginCommands(
	commands pluginCommandUseCases, openWork cliPluginWork, plugins textversion.TextPlugins, vaultDeps vaultwiring.Parts, limits history.Limits,
) cli.PluginCommands {
	ports, err := vaultwiring.OpenRegistry(vaultDeps.RegistryPath)
	find := ports.Lookup
	if err != nil {
		find = appstate.UnopenedRegistry{Err: err}
	}
	return cli.PluginCommands{
		List:   commands.List,
		ByName: plugincommand.NewRunByName(find),
		Open: func(ctx context.Context, v domain.Vault) (plugincommand.Runner, func() error, error) {
			closeWork, err := openCLIPluginWork(openWork, ctx, v, plugins, vaultDeps, limits)
			if err != nil {
				return plugincommand.Runner{}, nil, err
			}
			return commands.Run, closeWork, nil
		},
	}
}

func openCLIPluginWork(
	openWork cliPluginWork, ctx context.Context, v domain.Vault, plugins textversion.TextPlugins, vaultDeps vaultwiring.Parts, limits history.Limits,
) (func() error, error) {
	db, err := vaultwiring.OpenIndex(vaultDeps, ctx)
	if err != nil {
		return nil, err
	}
	vaultDeps = vaultwiring.RecordHistory(vaultDeps, db, limits)
	storage := openVaultTextVersions(vaultDeps, db, plugins, vaultDeps.ChunkPolicy)
	pluginWork, err := openWork.open(storage, db, v)
	if err != nil {
		return nil, errors.Join(err, db.Close())
	}
	return run.CloseAfterWork(ctx, pluginWork, closeAfterPlugins(ctx, openWork.watch, db.Close)), nil
}

func closeAfterPlugins(ctx context.Context, watch PluginWatch, closeIndex func() error) func() error {
	return func() error {
		// The plugins take the events still queued for them as they stop, and read the index to handle them.
		err := StopPlugins(watch, context.WithoutCancel(ctx))
		if err != nil {
			err = fmt.Errorf("stop plugins: %w", err)
		}
		return errors.Join(err, closeIndex())
	}
}

func closeCLI(r *cliRun) error {
	var err error
	for _, closeOne := range slices.Backward(r.closers) {
		err = errors.Join(err, closeOne())
	}
	return err
}

func findServicePlugin(exec *PluginExecution, service string) (string, bool) {
	found, isFound := exec.Runtime.Resolver.ResolveService(service)
	return found.Manifest.ID, isFound
}
