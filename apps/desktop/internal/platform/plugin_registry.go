package platform

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/jiva-studio/numen/libs/core/kernel/container"
	"github.com/jiva-studio/numen/libs/plugin/catalog/publicregistry"
)

// registryURLVariable names the environment variable that replaces the address of the public plugin
// registry, for a registry served on this machine.
const registryURLVariable = "NUMEN_PLUGIN_REGISTRY_URL"

// The timing of the reads of the public plugin registry.
const (
	registryTTL        = time.Hour
	registryRetryAfter = 5 * time.Minute
	registryTimeout    = 10 * time.Second
)

func openPluginRegistry(management *container.PluginManagement, clock publicregistry.Clock) *publicregistry.Reader {
	reader := publicregistry.New(publicregistry.Config{
		URL:        getRegistryURL(os.Getenv),
		CachePath:  getRegistryCachePath(),
		TTL:        registryTTL,
		RetryAfter: registryRetryAfter,
		Client:     &http.Client{Timeout: registryTimeout},
		Clock:      clock,
		OnRevocationsChange: func() {
			reportPluginFailure("stop revoked plugins", container.StopRevokedPlugins(context.Background(), management))
		},
		OnFailure: reportRegistryFailure,
	})
	container.SetPluginRevocations(management, reader)
	return reader
}

// ReadPluginRegistry reads the public plugin registry in the background, so that a window learns the
// versions revoked since its last read without the plugin manager being opened.
func (i Installation) ReadPluginRegistry() {
	go i.Registry.ReadSecurity(context.Background())
}

func reportRegistryFailure(err error) {
	reportPluginFailure("read the plugin registry", err)
}

func getRegistryURL(getEnv func(string) string) string {
	if url := getEnv(registryURLVariable); url != "" {
		return url
	}
	return publicregistry.URL
}

func getRegistryCachePath() string {
	base, err := os.UserCacheDir()
	if err != nil {
		base = os.TempDir()
	}
	return filepath.Join(base, appFolder, "plugin-registry.json")
}
