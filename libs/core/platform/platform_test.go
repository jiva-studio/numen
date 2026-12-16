package platform

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/zalando/go-keyring"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/keychain"
	"github.com/jiva-studio/numen/libs/core/kernel/adapter/keychain/credfile"
	"github.com/jiva-studio/numen/libs/core/kernel/adapter/settings"
	"github.com/jiva-studio/numen/libs/plugin/catalog/indexsource"
	"github.com/jiva-studio/numen/libs/plugin/catalog/publicregistry"
)

func TestNewPluginServices(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	services := NewPluginServices(TargetEditor, filepath.Join(t.TempDir(), "index.db"))
	if services.Execution == nil || services.Preferences == nil || services.Endpoints == nil {
		t.Fatal("expected configured plugin host")
	}
	if services.Resources.PluginCatalog.InstallDir == "" || services.Resources.PluginCatalog.CacheDir == "" {
		t.Errorf("expected InstallDir and CacheDir to be set, got %+v", services.Resources.PluginCatalog)
	}

	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("XDG_CACHE_HOME", "")
	t.Setenv("HOME", "")
	noHome := NewPluginServices(TargetEditor, "")
	if noHome.Resources.PluginCatalog.InstallDir != "" || noHome.Resources.PluginCatalog.CacheDir != "" {
		t.Errorf("expected empty InstallDir and CacheDir without HOME, got %+v", noHome.Resources.PluginCatalog)
	}
}

func TestPluginServicesUseTheSystemKeychain(t *testing.T) {
	services := NewPluginServices(TargetFlashcards, "")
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

	services := NewPluginServices(TargetEditor, "")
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
	services := NewPluginServices(TargetEditor, "")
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

	_ = NewPluginServices(TargetEditor, customIndex)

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
