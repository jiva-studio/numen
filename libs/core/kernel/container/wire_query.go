package container

import (
	"github.com/jiva-studio/numen/libs/core/kernel/adapter/celquery"
	"github.com/jiva-studio/numen/libs/core/kernel/adapter/index/wordmatch"
	"github.com/jiva-studio/numen/libs/core/kernel/adapter/none"
	"github.com/jiva-studio/numen/libs/core/kernel/container/internal/connectionwiring"
	"github.com/jiva-studio/numen/libs/core/kernel/container/internal/searchwiring"
	"github.com/jiva-studio/numen/libs/core/kernel/container/internal/settingswiring"
	"github.com/jiva-studio/numen/libs/core/kernel/container/internal/vaultwiring"
	searchquerydomain "github.com/jiva-studio/numen/libs/core/kernel/domain/searchquery"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/searchfunctionbridge"
	"github.com/jiva-studio/numen/libs/core/kernel/port/connectionport"
	"github.com/jiva-studio/numen/libs/core/kernel/port/contenttypeport"
	"github.com/jiva-studio/numen/libs/core/kernel/port/machineport"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/modelcalls"

	searchqueryusecase "github.com/jiva-studio/numen/libs/core/kernel/usecase/searchquery"
)

// operationResultRows is the most stored results of connection operations the index keeps.
const operationResultRows = 200_000

func newFindSearchResults(
	ports queryPorts, settingsDeps settingswiring.Parts, searchDeps vaultwiring.TextSearch, db *vaultwiring.Index, source vaultwiring.SourceAccess, reports queryReports,
) *searchqueryusecase.FindSearchResults {
	limits, stageLimits := readSearchLimits(settingsDeps, reports.reportSettingsError)
	search := db.ChunkSearch()
	evaluate := searchqueryusecase.NewEvaluateQuery(searchqueryusecase.EvaluateQueryDeps{
		Documents: search,
		Chunks:    search,
		Contents:  db.NoteQueryReads(),
		Links:     db.NoteQueryReads(),
		Functions: ports.functions,
		Matcher:   wordmatch.NewMatcher(),
		Readers:   searchDeps.VaultReaders,
		Texts:     searchDeps.TextReaders,
		Source:    source.Queries,
		Floors:    searchwiring.NewFloorPolicy(db, source.FloorHint, reports.reportFloorError),
		Kinds:     searchqueryusecase.DocumentKinds{ContentTypes: ports.contentTypes, ReaderTypes: ports.readerTypes},
	})
	stages := searchqueryusecase.NewApplyStages(searchqueryusecase.ApplyStagesDeps{
		Calls:   ports.calls,
		Rows:    ports.rows,
		Resolve: ports.resolve,
		Results: db.GetOperationResults(operationResultRows),
		Clock:   ports.clock,
		Readers: searchDeps.VaultReaders,
		Texts:   searchDeps.TextReaders,
		Limits:  stageLimits,
	})
	return searchqueryusecase.NewFindSearchResults(searchqueryusecase.FindSearchResultsDeps{
		Parser:        celquery.NewParser(limits),
		GetCatalog:    ports.getCatalog,
		Clock:         ports.clock,
		Limits:        limits,
		Evaluate:      evaluate.Execute,
		FillDocuments: evaluate.FillDocuments,
		RunStages:     stages.Execute,
	})
}

func readSearchLimits(settingsDeps settingswiring.Parts, reportSettingsError func(error)) (searchquerydomain.Limits, searchquerydomain.StageLimits) {
	file, err := settingswiring.CreateSettingsStore(settingsDeps).ReadCheckedFile()
	if err != nil {
		reportError(reportSettingsError, err)
		return searchquerydomain.DefaultLimits(), searchquerydomain.DefaultStageLimits()
	}
	return file.Search.GetLimits()
}

// queryReports is where the searches of the query language report what they cannot read.
type queryReports struct {
	// reportSettingsError receives a settings file whose search limits cannot be read.
	reportSettingsError func(error)
	// reportFloorError receives a stored similarity floor that cannot be read.
	reportFloorError func(error)
}

type queryPorts struct {
	functions    searchqueryusecase.SearchFunctions
	contentTypes contenttypeport.ContentTypeTable
	readerTypes  contenttypeport.ReaderTypes
	getCatalog   func() searchquerydomain.Catalog
	clock        machineport.Clock
	resolve      connectionport.ResolveConnection
	rows         searchqueryusecase.RerankRows
	calls        connectionport.ModelCalls
}

func openQueryPorts(install pluginInstall, exec *PluginExecution, settingsDeps settingswiring.Parts, vaultDeps vaultwiring.Parts) queryPorts {
	ports := queryPorts{functions: searchfunctionbridge.Open(exec.Runtime.Activator), contentTypes: exec.Watch.ContentTypeTable, readerTypes: exec.Runtime.Manifests,
		getCatalog: searchwiring.GetSearchCatalog(exec.Runtime.Manifests), clock: vaultDeps.Clock, rows: none.RerankRows{}}
	connections, ok := connectionwiring.OpenConnectionDeps(getConnectionPlugins(install, exec), settingsDeps, vaultDeps)
	if !ok {
		return ports
	}
	ports.resolve = connectionwiring.GetResolve(connections)
	ports.rows = modelcalls.NewRows(ports.resolve, connectionwiring.GetRowLister(connections, connectionwiring.OpenConnectionRows(getConnectionPlugins(install, exec), settingsDeps, vaultDeps)), nil)
	ports.calls = connectionwiring.GetForwardedCalls(settingsDeps.ConnectionTypes, install.Endpoints.Endpoint)
	return ports
}
