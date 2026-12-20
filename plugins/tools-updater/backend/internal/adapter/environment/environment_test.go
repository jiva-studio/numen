package environment

import (
	"runtime"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/hostcall"
	"github.com/jiva-studio/numen/plugins/tools-updater/backend/domain/release"
)

// setInstallation sets the variables GetInstallation reads, each empty unless named.
func setInstallation(t *testing.T, values map[string]string) {
	t.Helper()
	for _, name := range []string{hostcall.StoreEnv, "APPIMAGE", "FLATPAK_ID", "SNAP", "SNAP_REVISION"} {
		t.Setenv(name, values[name])
	}
}

func TestAnApplicationStartedFromAnAppImageIsAnAppImageInstallation(t *testing.T) {
	setInstallation(t, map[string]string{"APPIMAGE": "/home/reader/Applications/numen.AppImage"})

	if got := GetInstallation(); got.Package != release.PackageAppImage || got.Store != "" || got.Arch != runtime.GOARCH {
		t.Errorf("installation = %+v, want an AppImage on %s", got, runtime.GOARCH)
	}
}

func TestAnApplicationInAFlatpakIsAFlatpakInstallation(t *testing.T) {
	setInstallation(t, map[string]string{"FLATPAK_ID": "md.numen.Numen"})

	if got := GetInstallation(); got.Package != release.PackageFlatpak || got.Store != "" {
		t.Errorf("installation = %+v, want a Flatpak", got)
	}
}

func TestASnapInstalledFromAFileIsASnapInstallation(t *testing.T) {
	setInstallation(t, map[string]string{"SNAP": "/snap/numen/x1", "SNAP_REVISION": "x1"})

	if got := GetInstallation(); got.Package != release.PackageSnap || got.Store != "" {
		t.Errorf("installation = %+v, want a snap from a file", got)
	}
}

func TestASnapFromTheStoreIsNoSnapFileInstallation(t *testing.T) {
	setInstallation(t, map[string]string{hostcall.StoreEnv: "snap", "SNAP": "/snap/numen/42", "SNAP_REVISION": "42"})

	if got := GetInstallation(); got.Package != "" || got.Store != "snap" {
		t.Errorf("installation = %+v, want the snap store and no package", got)
	}
}

func TestARevisionOutsideASnapIsNoSnapInstallation(t *testing.T) {
	setInstallation(t, map[string]string{"SNAP_REVISION": "x1"})

	if got := GetInstallation(); got.Package != "" {
		t.Errorf("installation = %+v, want no package", got)
	}
}
