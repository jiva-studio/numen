//go:build linux

package desktophost

import (
	"fmt"
	"os"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/settings"
	"github.com/jiva-studio/numen/libs/core/kernel/container"
)

const dmabufEnv = "WEBKIT_DISABLE_DMABUF_RENDERER"

// ApplyWebviewEnvironment applies Linux WebKit environment settings from cfg. It runs after the
// launch rules, so a variable a rule set stands.
func ApplyWebviewEnvironment(cfg container.Config, appName string) {
	path, err := settings.LocateFile(cfg.SettingsPath, cfg.RegistryPath)
	if err != nil {
		applyDmabufEnvironment(settings.NewAppDeclaration().CreateDefaultFile().Performance.DisableDmabufRenderer, appName)
		return
	}
	applyDmabufEnvironment(settings.ReadDisableDmabufRenderer(path), appName)
}

func applyDmabufEnvironment(isDisabled bool, appName string) {
	if os.Getenv(dmabufEnv) != "" || !isDisabled {
		return
	}
	if err := os.Setenv(dmabufEnv, "1"); err != nil {
		fmt.Fprintln(os.Stderr, appName+":", err)
	}
}
