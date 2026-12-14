package environment

import (
	"runtime"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/hostcall"
)

func TestAnApplicationStartedFromAnAppImageIsAnAppImageInstallation(t *testing.T) {
	t.Setenv(hostcall.StoreEnv, "")
	t.Setenv(appImageEnv, "/home/reader/Applications/numen.AppImage")

	if got := GetInstallation(); !got.IsAppImage || got.Store != "" || got.Arch != runtime.GOARCH {
		t.Errorf("installation = %+v, want an AppImage on %s", got, runtime.GOARCH)
	}
}

func TestAnApplicationOutsideAnAppImageIsNoAppImageInstallation(t *testing.T) {
	t.Setenv(hostcall.StoreEnv, "snap")
	t.Setenv(appImageEnv, "")

	if got := GetInstallation(); got.IsAppImage || got.Store != "snap" {
		t.Errorf("installation = %+v, want the snap and no AppImage", got)
	}
}
