package container

import (
	windowkeptfiles "github.com/jiva-studio/numen/libs/core/kernel/adapter/window/keptfiles"
	"github.com/jiva-studio/numen/libs/core/kernel/container/internal/vaultwiring"
	"github.com/jiva-studio/numen/libs/core/kernel/container/internal/windowwiring"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/history"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/vectorrecipe"
)

// windowData is the keeping of the files of the history and the vectors beside a window. built is set once the window
// is built, before the keeping starts.
type windowData struct {
	files    *windowkeptfiles.Set
	deletion *vectorrecipe.DeleteVectorRecipe
	built    *windowkeptfiles.Window
}

// openWindowData adds the keeping of the files to what startup closes, leaves and wakes.
func openWindowData(
	c Config, exec *PluginExecution, res *Resources, startup *windowwiring.Startup, vaultDeps vaultwiring.Parts, limits history.Limits,
) windowData {
	built := &windowkeptfiles.Window{}
	keepHistory := vaultwiring.NewKeepHistoryFiles(vaultDeps, startup.DB, startup.Ports.Vaults, limits, getDataWake(exec))
	keepVectors, deletion := vaultwiring.NewVectorFiles(vaultDeps, startup.DB, startup.Ports.Vaults, built.GetCurrentRecipe,
		vaultwiring.VectorReports{Changed: getDataWake(exec), Imported: built.ReportImported})
	files := windowkeptfiles.NewSet(getErrorHandler(c.IndexPath, res), keepHistory, keepVectors)
	startup.Closers, startup.Leaving = append(startup.Closers, files.Stop), append(startup.Leaving, files.Leave)
	startup.WakeCoreData = files.Wake
	return windowData{files: files, deletion: deletion, built: built}
}
