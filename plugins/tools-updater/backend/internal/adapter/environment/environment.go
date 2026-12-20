// Package environment reads how the application was installed from the environment of the plugin process.
package environment

import (
	"os"
	"runtime"
	"strings"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/hostcall"
	"github.com/jiva-studio/numen/plugins/tools-updater/backend/domain/release"
	"github.com/jiva-studio/numen/plugins/tools-updater/backend/usecase/updates"
)

// The variables the package runtimes set: the AppImage runtime the path of the running AppImage, Flatpak
// the id of the running application (flatpak-run(1)), and snapd the folder and the revision of the snap.
const (
	appImageEnv     = "APPIMAGE"
	flatpakEnv      = "FLATPAK_ID"
	snapEnv         = "SNAP"
	snapRevisionEnv = "SNAP_REVISION"
)

// GetInstallation returns the store the host names, the architecture the plugin was built for and the Linux
// package the application runs from. snapd gives a snap installed from a file a revision that starts with "x".
func GetInstallation() updates.Installation {
	return updates.Installation{Store: hostcall.GetStore(), Arch: runtime.GOARCH, Package: getPackage()}
}

func getPackage() string {
	switch {
	case os.Getenv(appImageEnv) != "":
		return release.PackageAppImage
	case os.Getenv(flatpakEnv) != "":
		return release.PackageFlatpak
	case os.Getenv(snapEnv) != "" && strings.HasPrefix(os.Getenv(snapRevisionEnv), "x"):
		return release.PackageSnap
	}
	return ""
}
