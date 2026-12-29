package container

import (
	windowkeptfiles "github.com/jiva-studio/numen/libs/core/kernel/adapter/window/keptfiles"
	"github.com/jiva-studio/numen/libs/core/kernel/container/internal/vaultwiring"
	"github.com/jiva-studio/numen/libs/core/kernel/container/internal/windowwiring"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/history"
)

// windowData is the keeping of the files of the history, the vectors and the texts beside a window. built is set once the window
// is built, before the keeping starts.
type windowData struct {
	files   *windowkeptfiles.Set
	vectors vaultwiring.VectorFiles
	built   *windowkeptfiles.Window
}

func openWindowData(
	c Config, exec *PluginExecution, res *Resources, startup *windowwiring.Startup, vaultDeps vaultwiring.Parts, limits history.Limits,
) windowData {
	built := &windowkeptfiles.Window{}
	keepHistory := vaultwiring.NewKeepHistoryFiles(vaultDeps, startup.DB, startup.Ports.Vaults, limits, getDataWake(exec))
	vectors := vaultwiring.NewVectorFiles(vaultDeps, startup.DB, startup.Ports.Vaults, built.GetCurrentRecipe,
		vaultwiring.VectorReports{Changed: getDataWake(exec), Imported: built.ReportImported})
	arrived, keepers := []windowkeptfiles.ArrivedReader{vectors.Keep}, []windowkeptfiles.Keeper{keepHistory, vectors.Keep}
	if vaultDeps.TextVersions != nil {
		texts := vaultwiring.NewKeepTextFiles(vaultDeps.TextVersions, startup.Ports.Vaults, vaultDeps.Clock)
		arrived, keepers = append(arrived, texts), append(keepers, texts)
	}
	files := windowkeptfiles.NewSet(getErrorHandler(c.IndexPath, res), arrived, keepers...)
	startup.Closers, startup.Leaving = append(startup.Closers, files.Stop), append(startup.Leaving, files.Leave)
	startup.WakeCoreData = files.Wake
	return windowData{files: files, vectors: vectors, built: built}
}
