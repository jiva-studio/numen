package platform

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/zalando/go-keyring"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/keychain"
	"github.com/jiva-studio/numen/libs/core/kernel/adapter/keychain/credfile"
	"github.com/jiva-studio/numen/libs/core/kernel/adapter/settings"
	"github.com/jiva-studio/numen/libs/core/kernel/container"
	"github.com/jiva-studio/numen/libs/plugin/catalog/indexsource"
	"github.com/jiva-studio/numen/libs/plugin/catalog/publicregistry"
)

func TestNewPluginServices(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	services := NewPluginServices(TargetNotes, filepath.Join(t.TempDir(), "index.db"))
	if services.Execution == nil || services.Preferences == nil || services.Endpoints == nil {
		t.Fatal("expected configured plugin host")
	}
	if services.Resources.PluginCatalog.InstallDir == "" || services.Resources.PluginCatalog.CacheDir == "" {
		t.Errorf("expected InstallDir and CacheDir to be set, got %+v", services.Resources.PluginCatalog)
	}

	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("XDG_CACHE_HOME", "")
	t.Setenv("HOME", "")
	noHome := NewPluginServices(TargetNotes, "")
	if noHome.Resources.PluginCatalog.InstallDir != "" || noHome.Resources.PluginCatalog.CacheDir != "" {
		t.Errorf("expected empty InstallDir and CacheDir without HOME, got %+v", noHome.Resources.PluginCatalog)
	}
}

func TestPluginServicesUseTheSystemKeychain(t *testing.T) {
	services := NewPluginServices(TargetCards, "")
	if services.Resources.Stores.Keys == nil {
		t.Error("the desktop configuration names no key store")
	}

	keyring.MockInitWithError(keyring.ErrUnsupportedPlatform)
	configHome := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", configHome)
	withDir := getKeyStore()
	if withDir == nil {
		t.Fatal("expected non-nil key store when settings path is available")
	}
	withDir.UsePlaintextFile()
	if err := withDir.SetKey(t.Context(), "test-key", "test-val"); err != nil {
		t.Fatalf("SetKey with configured fallback dir failed: %v", err)
	}

	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("HOME", "")
	withoutDir := getKeyStore()
	if withoutDir == nil {
		t.Fatal("expected non-nil zero key store when settings path fails")
	}
	if err := withoutDir.SetKey(t.Context(), "test-key", "test-val"); err == nil {
		t.Fatal("expected SetKey on zero key store without keychain to fail")
	}
}

func TestReportPluginFailure(t *testing.T) {
	origStderr := os.Stderr
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	os.Stderr = w
	t.Cleanup(func() {
		os.Stderr = origStderr
	})

	reportPluginFailure("discover plugins", nil)
	reportPluginHost(errors.New("bad manifest"))
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	out, err := io.ReadAll(r)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := string(out), "numen: plugin host: bad manifest\n"; got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestGetConfigListsThePluginsOfTheIndex(t *testing.T) {
	t.Setenv("NUMEN_DEV", "")
	dir := t.TempDir()
	t.Setenv("NUMEN_PLUGINS_PATH", dir)
	index := `{"plugins":[{"id":"org.example.offered","name":"Offered","version":"1.0.0"}]}`
	if err := os.WriteFile(filepath.Join(dir, indexsource.FileName), []byte(index), 0o600); err != nil {
		t.Fatal(err)
	}

	services := NewPluginServices(TargetNotes, "")
	sources := services.Resources.PluginCatalog.Sources

	if len(sources) != 2 {
		t.Fatalf("%d catalog sources, want the plugin folders and the plugin index", len(sources))
	}
	entries, err := sources[1].List(t.Context())
	if err != nil || len(entries) != 1 || entries[0].ID != "org.example.offered" {
		t.Errorf("List = %+v, %v; want the plugin of the index", entries, err)
	}

	work := t.TempDir()
	devPlugin := filepath.Join(work, "plugins", "sample")
	if err := os.MkdirAll(devPlugin, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(devPlugin, "manifest.json"), []byte(`{"id":"md.numen.dev","name":"Dev","version":"1.0.0"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Chdir(work)

	t.Setenv("NUMEN_DEV", "")
	if list, err := getIndexSource(nil).List(t.Context()); err != nil || len(list) != 0 {
		t.Errorf("expected no dev manifest fallback in release mode, got %+v (%v)", list, err)
	}
	t.Setenv("NUMEN_DEV", "1")
	if list, err := getIndexSource(nil).List(t.Context()); err != nil || len(list) != 1 {
		t.Errorf("expected dev manifest fallback in dev mode, got %+v (%v)", list, err)
	}
}

func TestCredentialsFileChoiceIsAppliedToTheKeyStore(t *testing.T) {
	keyring.MockInitWithError(keyring.ErrUnsupportedPlatform)
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("HOME", t.TempDir())
	path, err := settings.GetPath()
	if err != nil {
		t.Fatal(err)
	}
	if err := settings.WriteCredentialsFile(path, settings.CredentialsFilePlaintext); err != nil {
		t.Fatal(err)
	}
	store := getKeyStore()

	applyCredentialsFile(store, &keychain.Passphrase{})

	if err := store.SetKey(t.Context(), "test-key", "test-val"); err != nil {
		t.Fatalf("SetKey after the plaintext choice: %v", err)
	}
}

func TestACredentialsFileWithoutAChoiceRefusesKeys(t *testing.T) {
	keyring.MockInitWithError(keyring.ErrUnsupportedPlatform)
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("HOME", t.TempDir())
	store := getKeyStore()

	applyCredentialsFile(store, &keychain.Passphrase{})

	if err := store.SetKey(t.Context(), "test-key", "test-val"); !errors.Is(err, credfile.ErrFileBackendNotConfirmed) {
		t.Fatalf("SetKey = %v, want ErrFileBackendNotConfirmed", err)
	}
}

func TestTheDesktopCoreKeepsTheRegistryOfAbsentFiles(t *testing.T) {
	if !GetConfig().Absent {
		t.Error("the desktop config does not open the registry of absent files")
	}
}

func TestCredentialsFilePassphraseChoiceIsAppliedToTheKeyStore(t *testing.T) {
	keyring.MockInitWithError(keyring.ErrUnsupportedPlatform)
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("HOME", t.TempDir())
	t.Setenv("AppData", t.TempDir())
	path, err := settings.GetPath()
	if err != nil {
		t.Fatal(err)
	}
	if err := settings.WriteCredentialsFile(path, settings.CredentialsFilePassphrase); err != nil {
		t.Fatal(err)
	}
	store := getKeyStore()
	passphrase := &keychain.Passphrase{}
	passphrase.Set("secret-pass")

	applyCredentialsFile(store, passphrase)

	if err := store.SetKey(t.Context(), "test-key", "test-val"); err != nil {
		t.Fatalf("SetKey after the passphrase choice: %v", err)
	}
}

func TestThePackageCacheFolderIsSharedInTheUserCacheFolder(t *testing.T) {
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	t.Setenv("HOME", t.TempDir())
	t.Setenv("LocalAppData", t.TempDir())

	dir, err := getPackageCacheDir()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if filepath.Base(dir) != "packages" || filepath.Base(filepath.Dir(dir)) != "numen" {
		t.Errorf("package cache folder = %s, want .../numen/packages", dir)
	}

	t.Setenv("XDG_CACHE_HOME", "")
	t.Setenv("HOME", "")
	t.Setenv("LocalAppData", "")
	if _, err := getPackageCacheDir(); err == nil || errors.Unwrap(err) == nil {
		t.Errorf("expected wrapped error when no user cache dir environment is set, got %v", err)
	}
}

func TestGetRegistryURLPrefersTheEnvironmentVariable(t *testing.T) {
	local := "http://127.0.0.1:8099/latest.json"
	getEnv := func(name string) string {
		if name == registryURLVariable {
			return local
		}
		return ""
	}
	if got := getRegistryURL(getEnv); got != local {
		t.Errorf("getRegistryURL = %q, want %q", got, local)
	}
	if got := getRegistryURL(func(string) string { return "" }); got != publicregistry.URL {
		t.Errorf("getRegistryURL = %q, want the public registry", got)
	}
}

func TestTheCatalogReadsTheSecurityOfThePublicRegistry(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	services := NewPluginServices(TargetNotes, "")
	if services.Resources.PluginCatalog.Security == nil || services.Registry == nil {
		t.Fatal("the catalog reads no security feed")
	}
	if services.Resources.PluginCatalog.Security != services.Registry {
		t.Errorf("the security feed is %T, want the public registry reader", services.Resources.PluginCatalog.Security)
	}
}

func TestNewPluginServicesWritesLogsNextToTheGivenIndexPath(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, "config"))
	t.Setenv("XDG_CACHE_HOME", filepath.Join(home, "cache"))
	t.Setenv("XDG_DATA_HOME", filepath.Join(home, "data"))
	t.Setenv("AppData", filepath.Join(home, "appdata"))
	t.Setenv("LocalAppData", filepath.Join(home, "localappdata"))
	t.Setenv("NUMEN_DEV", "")

	pluginsDir := t.TempDir()
	brokenPlugin := filepath.Join(pluginsDir, "broken")
	if err := os.MkdirAll(brokenPlugin, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(brokenPlugin, "manifest.json"), []byte("{invalid"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("NUMEN_PLUGINS_PATH", pluginsDir)

	customDir := t.TempDir()
	customIndex := filepath.Join(customDir, "index.db")

	_ = NewPluginServices(TargetNotes, customIndex)

	customLogs, err := filepath.Glob(filepath.Join(customDir, "logs", "numen-*.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	if len(customLogs) != 1 {
		t.Fatalf("custom log files = %v, want 1 in %s", customLogs, filepath.Join(customDir, "logs"))
	}

	defaultIndex := GetConfig().IndexPath
	defaultLogs, err := filepath.Glob(filepath.Join(filepath.Dir(defaultIndex), "logs", "numen-*.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	if len(defaultLogs) != 0 {
		t.Errorf("default log files = %v, want none", defaultLogs)
	}
}

// isolateUserFolders points the configuration, cache and data folders of the user into new temporary folders.
func isolateUserFolders(t *testing.T) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, "config"))
	t.Setenv("XDG_CACHE_HOME", filepath.Join(home, "cache"))
	t.Setenv("XDG_DATA_HOME", filepath.Join(home, "data"))
	t.Setenv("AppData", filepath.Join(home, "appdata"))
	t.Setenv("LocalAppData", filepath.Join(home, "localappdata"))
	t.Setenv("NUMEN_DEV", "")
	t.Setenv("NUMEN_PLUGINS_PATH", t.TempDir())
}

// removeUserFolders leaves the user with no configuration folder, and the temporary folder and the working folder in
// new temporary folders.
func removeUserFolders(t *testing.T) (temp, work string) {
	t.Helper()
	temp, work = t.TempDir(), t.TempDir()
	for _, name := range []string{"HOME", "XDG_CONFIG_HOME", "XDG_CACHE_HOME", "AppData", "LocalAppData"} {
		t.Setenv(name, "")
	}
	for _, name := range []string{"TMPDIR", "TMP", "TEMP"} {
		t.Setenv(name, temp)
	}
	t.Chdir(work)
	return temp, work
}

// writePlugin writes the manifest of a plugin, and the file its backend names, into a plugin
// folder that the plugin services discover.
func writePlugin(t *testing.T, manifest string) {
	t.Helper()
	dir := filepath.Join(os.Getenv("NUMEN_PLUGINS_PATH"), "atlas")
	if err := os.MkdirAll(filepath.Join(dir, "bin"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "manifest.json"), []byte(manifest), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "bin", "atlas"), []byte("backend"), 0o600); err != nil {
		t.Fatal(err)
	}
}

func stopPlugins(t *testing.T, services Installation) {
	t.Helper()
	t.Cleanup(func() {
		if err := container.StopPlugins(services.Execution.Watch, context.WithoutCancel(t.Context())); err != nil {
			t.Error(err)
		}
	})
}

func TestThePluginServicesKeepKeysInTheCredentialsFileTheSettingsChose(t *testing.T) {
	keyring.MockInitWithError(keyring.ErrUnsupportedPlatform)
	isolateUserFolders(t)
	path, err := settings.GetPath()
	if err != nil {
		t.Fatal(err)
	}
	if err := settings.WriteCredentialsFile(path, settings.CredentialsFilePlaintext); err != nil {
		t.Fatal(err)
	}

	services := NewPluginServices(TargetNotes, "")
	stopPlugins(t, services)

	if err := services.Resources.Stores.Keys.SetKey(t.Context(), "test-key", "test-val"); err != nil {
		t.Errorf("SetKey with the plaintext file the settings chose: %v", err)
	}
}

func TestTheKeyFileOfThePluginServicesTurnsTheirKeyStoreToPlaintext(t *testing.T) {
	keyring.MockInitWithError(keyring.ErrUnsupportedPlatform)
	isolateUserFolders(t)
	services := NewPluginServices(TargetNotes, "")
	stopPlugins(t, services)

	if err := services.Resources.KeyFile.UsePlaintext(t.Context()); err != nil {
		t.Fatalf("UsePlaintext: %v", err)
	}

	if err := services.Resources.Stores.Keys.SetKey(t.Context(), "test-key", "test-val"); err != nil {
		t.Errorf("SetKey after the key file turned to plaintext: %v", err)
	}
}

func TestThePluginServicesKeepTheDeviceChainBesideTheSettings(t *testing.T) {
	isolateUserFolders(t)
	path, err := settings.GetPath()
	if err != nil {
		t.Fatal(err)
	}
	services := NewPluginServices(TargetNotes, "")
	stopPlugins(t, services)

	if err := services.Resources.Stores.Chains.Write(t.Context(), []byte("chain")); err != nil {
		t.Fatal(err)
	}

	if got, err := os.ReadFile(filepath.Join(filepath.Dir(path), "identity", "chain.bin")); err != nil || string(got) != "chain" {
		t.Errorf("chain file beside the settings = %q, %v; want the chain written", got, err)
	}
}

func TestTheDeviceChainIsKeptInTheTemporaryFolderWithoutAConfigurationFolder(t *testing.T) {
	temp, work := removeUserFolders(t)

	if err := getChainStore().Write(t.Context(), []byte("chain")); err != nil {
		t.Fatal(err)
	}

	if got, err := os.ReadFile(filepath.Join(temp, "identity", "chain.bin")); err != nil || string(got) != "chain" {
		t.Errorf("chain file in the temporary folder = %q, %v; want the chain written", got, err)
	}
	if _, err := os.Stat(filepath.Join(work, "identity")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the chain is kept in the working folder: %v", err)
	}
}

func TestAKeyStoreWithoutAConfigurationFolderKeepsNoCredentialsFile(t *testing.T) {
	keyring.MockInitWithError(keyring.ErrUnsupportedPlatform)
	_, work := removeUserFolders(t)
	store := getKeyStore()
	store.UsePlaintextFile()

	if err := store.SetKey(t.Context(), "test-key", "test-val"); err == nil {
		t.Error("SetKey kept the key without a keychain or a configuration folder")
	}
	if _, err := os.Stat(filepath.Join(work, "credentials")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the credentials are kept in the working folder: %v", err)
	}
}

func TestAPluginThatRequiresTheIdentityServesOnADeviceWithOne(t *testing.T) {
	keyring.MockInitWithError(keyring.ErrUnsupportedPlatform)
	isolateUserFolders(t)
	path, err := settings.GetPath()
	if err != nil {
		t.Fatal(err)
	}
	if err := settings.WriteCredentialsFile(path, settings.CredentialsFilePlaintext); err != nil {
		t.Fatal(err)
	}
	keys := keychain.NewSystemStore(filepath.Dir(path))
	keys.UsePlaintextFile()
	if err := keys.SetKey(t.Context(), "identity", "the identity of this device"); err != nil {
		t.Fatal(err)
	}
	writePlugin(t, `{"id":"org.example.atlas","name":"Atlas","version":"1.0.0","backend":{"entrypoint":"bin/atlas","requires":["identity"]}}`)

	services := NewPluginServices(TargetNotes, "")
	stopPlugins(t, services)

	if !services.Execution.Runtime.Resolver.CanServe("org.example.atlas") {
		t.Error("a plugin that requires the identity does not serve on a device that has one")
	}
}

func TestTheDesktopConfigurationKeepsTheIndexInTheDataFolder(t *testing.T) {
	isolateUserFolders(t)
	want, err := GetIndexPath()
	if err != nil {
		t.Fatal(err)
	}

	if got := GetConfig().IndexPath; got != want {
		t.Errorf("index of the desktop configuration = %q, want %q", got, want)
	}
}
