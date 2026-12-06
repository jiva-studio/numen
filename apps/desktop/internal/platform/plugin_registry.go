package platform

import (
	"context"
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

// openPluginRegistry returns the reader of the public plugin registry, makes the host refuse the
// versions it revokes and stops a running plugin whose version a later read revokes. Nothing is read
// until the catalog is listed or ReadPluginRegistry is called.
func openPluginRegistry(management *container.PluginManagement) *publicregistry.Reader {
	reader := publicregistry.New(publicregistry.Config{
		URL:        getRegistryURL(os.Getenv),
		CachePath:  getRegistryCachePath(),
		TTL:        registryTTL,
		RetryAfter: registryRetryAfter,
		Timeout:    registryTimeout,
		Now:        time.Now,
		OnRevocationsChange: func() {
			reportPluginFailure("stop revoked plugins", container.StopRevokedPlugins(context.Background(), management))
		},
		OnFailure: reportRegistryFailure,
	})
	management.Revocations.Replace(reader)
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
