// Package platform is what this machine supplies to the core that a settings
// file cannot name: the plugin host and the keychain the keys are kept in.
//
// Every entry point of this application begins from the configuration here, so
// a window and the command line reach the same machine.
package platform

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"

	"github.com/jiva-studio/numen/apps/desktop/internal/keychain"
	"github.com/jiva-studio/numen/apps/desktop/internal/plugindirs"
	"github.com/jiva-studio/numen/libs/core/kernel/adapter/identityfile"
	"github.com/jiva-studio/numen/libs/core/kernel/adapter/settings"
	"github.com/jiva-studio/numen/libs/core/kernel/container"
	"github.com/jiva-studio/numen/libs/plugin/catalog/catalog"
	"github.com/jiva-studio/numen/libs/plugin/catalog/indexsource"
	"github.com/jiva-studio/numen/libs/plugin/catalog/localsource"
	"github.com/jiva-studio/numen/libs/plugin/catalog/publicregistry"
)

// The windows a plugin names as the places it works in.
const (
	// TargetEditor is the editor window.
	TargetEditor = "desktop.editor"
	// TargetFlashcards is the flashcards window.
	TargetFlashcards = "desktop.flashcards"
)

// GetConfig returns the desktop launch paths.
func GetConfig() container.Config {
	cfg := container.Config{Absent: true}
	if path, err := GetIndexPath(); err == nil {
		cfg.IndexPath = path
	}
	return cfg
}

// Installation holds the roles built when a desktop application starts.
type Installation struct {
	Execution   *container.PluginExecution
	Preferences *container.PluginPreferences
	Endpoints   *container.PluginEndpoints
	Resources   *container.Resources
	Registry    *publicregistry.Reader
}

// NewPluginServices builds the plugin host and shared resources of a desktop window or command.
func NewPluginServices(target, indexPath string) Installation {
	dirs := plugindirs.GetDirs()
	res := container.NewResources()
	store := getKeyStore()
	passphrase := &keychain.Passphrase{}
	applyCredentialsFile(store, passphrase)
	container.SetKeys(res, store)
	container.GetIdentityProgress(res).NotifyChange()
	res.KeyFile = keychain.NewKeyFile(store, passphrase)
	res.Stores.Chains = getChainStore()
	var management *container.PluginManagement
	registry := openPluginRegistry(func() error { return container.StopRevokedPlugins(context.Background(), management) }, container.GetClock(res))
	management, supervision, discoverErr := container.OpenPluginRoles(res, container.PluginHostRequest{
		Target: target, Dirs: dirs, IndexPath: indexPath, Report: reportPluginHost,
		OnAccount:   func(follow func(context.Context)) { follow(context.Background()) },
		Revocations: registry,
	})
	execution, preferences, endpoints := container.CreatePluginHost(management, supervision)
	reportPluginFailure("discover plugins", discoverErr)
	container.NewErrorLog(container.Config{Paths: container.Paths{IndexPath: indexPath}}, res, "Numen could not discover its plugins")(discoverErr)
	cacheRoot, dataRoot := getStorageRoots(runtime.GOOS, os.Getenv, os.UserCacheDir, os.UserHomeDir)
	preferences.SetStorage(cacheRoot, dataRoot)
	res.PluginCatalog = getCatalogConfig(target, dirs, execution.Runtime.Listing.IsPluginEnabled, registry)
	return Installation{Execution: execution, Preferences: preferences, Endpoints: endpoints, Resources: res, Registry: registry}
}

func reportPluginHost(err error) {
	reportPluginFailure("plugin host", err)
}

func reportPluginFailure(stage string, err error) {
	if err != nil {
		fmt.Fprintf(os.Stderr, "numen: %s: %v\n", stage, err)
	}
}

func getChainStore() *identityfile.Chain {
	path, err := settings.GetPath()
	if err != nil {
		return identityfile.Open(os.TempDir())
	}
	return identityfile.Open(filepath.Dir(path))
}

func applyCredentialsFile(store *keychain.Store, passphrase *keychain.Passphrase) {
	path, err := settings.GetPath()
	if err != nil {
		return
	}
	switch settings.ReadCredentialsFile(path) {
	case settings.CredentialsFilePlaintext:
		store.UsePlaintextFile()
	case settings.CredentialsFilePassphrase:
		store.UsePassphraseFile(passphrase)
	}
}

func getKeyStore() *keychain.Store {
	path, err := settings.GetPath()
	if err != nil {
		return &keychain.Store{}
	}
	return keychain.NewSystemStore(filepath.Dir(path))
}

func getCatalogConfig(target string, pluginDirs []string, isEnabled localsource.SettingsFunc, security catalog.SecurityFeed) catalog.Config {
	local := localsource.New(slices.Clone(pluginDirs), isEnabled)
	config := catalog.Config{Target: target, Sources: []catalog.Source{local, getIndexSource(pluginDirs)}, Security: security, InstallDir: "", CacheDir: ""}
	if configDir, err := os.UserConfigDir(); err == nil {
		config.InstallDir = filepath.Join(configDir, "numen", "plugins")
	}
	if cacheDir, err := getPackageCacheDir(); err == nil {
		config.CacheDir = cacheDir
	}
	return config
}

func getPackageCacheDir() (string, error) {
	base, err := os.UserCacheDir()
	if err != nil {
		return "", fmt.Errorf("find the user cache folder: %w", err)
	}
	return filepath.Join(base, appFolder, "packages"), nil
}

func getIndexSource(pluginDirs []string) *indexsource.Source {
	// gomutants:disable-next-line reason="the capacity of the made value does not change what the function returns"
	indexPaths := make([]string, 0, len(pluginDirs))
	for _, dir := range pluginDirs {
		indexPaths = append(indexPaths, filepath.Join(dir, indexsource.FileName))
	}
	var manifestDirs []string
	if plugindirs.IsDev() {
		manifestDirs = plugindirs.GetDevDirs()
	}
	return indexsource.New(indexPaths, manifestDirs)
}
