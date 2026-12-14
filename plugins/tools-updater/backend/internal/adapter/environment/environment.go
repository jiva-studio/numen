// Package environment reads how the application was installed from the environment of the plugin process.
package environment

import (
	"os"
	"runtime"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/hostcall"
	"github.com/jiva-studio/numen/plugins/tools-updater/backend/usecase/updates"
)

// appImageEnv names the variable the AppImage runtime sets to the path of the running AppImage.
const appImageEnv = "APPIMAGE"

// GetInstallation returns the store the host names, the architecture the plugin was built for and whether the
// application runs from an AppImage.
func GetInstallation() updates.Installation {
	return updates.Installation{Store: hostcall.GetStore(), Arch: runtime.GOARCH, IsAppImage: os.Getenv(appImageEnv) != ""}
}
