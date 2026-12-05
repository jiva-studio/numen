package hostcall

import (
	"os"
	"slices"
	"strings"
)

const (
	// PluginPortEnv names the environment variable holding the port the plugin listens on.
	PluginPortEnv = "NUMEN_PLUGIN_PORT"
	// PluginIDEnv names the environment variable holding the plugin id.
	PluginIDEnv = "NUMEN_PLUGIN_ID"
	// VaultPathEnv names the environment variable holding the vault folder.
	VaultPathEnv = "NUMEN_VAULT_PATH"
	// RunModeEnv names the environment variable holding the run mode the host started the plugin in.
	RunModeEnv = "NUMEN_RUN_MODE"
	// RunModeMock is the run mode in which the plugin answers with mock engines instead of real ones.
	RunModeMock = "mock"
)

// IsMockRun reports whether the host started the plugin to run on mock engines.
func IsMockRun() bool {
	return os.Getenv(RunModeEnv) == RunModeMock
}

// GetChildEnvironment returns the environment of the process as name=value entries without the
// variables the host sets for the plugin, so a child process does not inherit the plugin token or
// the host endpoint.
func GetChildEnvironment() []string {
	hostEnvs := []string{HostPortEnv, PluginTokenEnv, PluginPortEnv, PluginIDEnv, VaultPathEnv, RunModeEnv}
	return slices.DeleteFunc(os.Environ(), func(entry string) bool {
		name, _, _ := strings.Cut(entry, "=")
		return slices.Contains(hostEnvs, name)
	})
}
