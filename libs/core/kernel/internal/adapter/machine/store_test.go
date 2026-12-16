package machine

import (
	"os"
	"path/filepath"
	"testing"
)

func newEnv(vars map[string]string) func(string) (string, bool) {
	return func(name string) (string, bool) {
		value, ok := vars[name]
		return value, ok
	}
}

func TestGetStoreNamesNoStoreForAnInstallFromTheReleasePage(t *testing.T) {
	root := t.TempDir()
	got := getInstallationStore(installation{root: root, lookupEnv: newEnv(nil), executable: filepath.Join(root, "opt", "numen", "numen")})
	if got != "" {
		t.Errorf("getInstallationStore = %q, want none", got)
	}
}

func TestGetStoreNamesTheMicrosoftStoreForAnExecutableInsideItsPackage(t *testing.T) {
	root := t.TempDir()
	pkg := filepath.Join(root, "WindowsApps", "Numen_1.0.0.0_x64")
	got := getInstallationStore(installation{root: root, lookupEnv: newEnv(nil), executable: filepath.Join(pkg, "numen-notes.exe"), packagePath: pkg})
	if got != microsoftStore {
		t.Errorf("getInstallationStore = %q, want %q", got, microsoftStore)
	}
}

func TestGetStoreNamesNoStoreForAnExecutableThatInheritedAPackageIdentity(t *testing.T) {
	root := t.TempDir()
	pkg := filepath.Join(root, "WindowsApps", "Other_1.0.0.0_x64")
	got := getInstallationStore(installation{root: root, lookupEnv: newEnv(nil), executable: filepath.Join(root, "Numen", "numen-notes.exe"), packagePath: pkg})
	if got != "" {
		t.Errorf("getInstallationStore = %q, want none", got)
	}
}

func TestGetStoreNamesTheSnapStoreForAnExecutableInsideTheSnap(t *testing.T) {
	root := t.TempDir()
	folder := filepath.Join(root, "snap", "numen-md", "12")
	env := newEnv(map[string]string{"SNAP": folder, "SNAP_NAME": "numen-md"})
	got := getInstallationStore(installation{root: root, lookupEnv: env, executable: filepath.Join(folder, "bin", "numen-notes")})
	if got != snapStore {
		t.Errorf("getInstallationStore = %q, want %q", got, snapStore)
	}
}

func TestGetStoreNamesNoStoreForAnExecutableThatInheritedTheEnvironmentOfASnap(t *testing.T) {
	root := t.TempDir()
	folder := filepath.Join(root, "snap", "editor", "7")
	env := newEnv(map[string]string{"SNAP": folder, "SNAP_NAME": "editor"})
	got := getInstallationStore(installation{root: root, lookupEnv: env, executable: filepath.Join(root, "usr", "bin", "numen-notes")})
	if got != "" {
		t.Errorf("getInstallationStore = %q, want none", got)
	}
}

func TestGetStoreNamesNoStoreForAnEmptySnapOrOneWithoutAName(t *testing.T) {
	root := t.TempDir()
	folder := filepath.Join(root, "snap", "numen-md", "12")
	executable := filepath.Join(folder, "bin", "numen-notes")
	for _, vars := range []map[string]string{{"SNAP": "", "SNAP_NAME": "numen-md"}, {"SNAP": folder}} {
		if got := getInstallationStore(installation{root: root, lookupEnv: newEnv(vars), executable: executable}); got != "" {
			t.Errorf("getInstallationStore over %v = %q, want none", vars, got)
		}
	}
}

func TestGetStoreNamesFlatpakWhenTheSandboxHasItsInfoFile(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, ".flatpak-info"), []byte("[Application]\nname=md.numen.Numen\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	got := getInstallationStore(installation{root: root, lookupEnv: newEnv(map[string]string{"FLATPAK_ID": "md.numen.Numen"}), executable: filepath.Join(root, "app", "bin", "numen-notes")})
	if got != flatpakStore {
		t.Errorf("getInstallationStore = %q, want %q", got, flatpakStore)
	}
}

func TestGetStoreNamesNoStoreForAFlatpakIDWithoutTheInfoFile(t *testing.T) {
	root := t.TempDir()
	got := getInstallationStore(installation{root: root, lookupEnv: newEnv(map[string]string{"FLATPAK_ID": "md.numen.Numen"}), executable: filepath.Join(root, "usr", "bin", "numen-notes")})
	if got != "" {
		t.Errorf("getInstallationStore = %q, want none", got)
	}
}
