package machine

import (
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
	got := getInstallationStore(installation{lookupEnv: newEnv(nil), executable: filepath.Join(root, "opt", "numen", "numen")})
	if got != "" {
		t.Errorf("getInstallationStore = %q, want none", got)
	}
}

func TestGetStoreNamesTheMicrosoftStoreForAnExecutableInsideItsPackage(t *testing.T) {
	root := t.TempDir()
	pkg := filepath.Join(root, "WindowsApps", "Numen_1.0.0.0_x64")
	got := getInstallationStore(installation{lookupEnv: newEnv(nil), executable: filepath.Join(pkg, "numen-notes.exe"), packagePath: pkg})
	if got != microsoftStore {
		t.Errorf("getInstallationStore = %q, want %q", got, microsoftStore)
	}
}

func TestGetStoreNamesNoStoreForAnExecutableThatInheritedAPackageIdentity(t *testing.T) {
	root := t.TempDir()
	pkg := filepath.Join(root, "WindowsApps", "Other_1.0.0.0_x64")
	got := getInstallationStore(installation{lookupEnv: newEnv(nil), executable: filepath.Join(root, "Numen", "numen-notes.exe"), packagePath: pkg})
	if got != "" {
		t.Errorf("getInstallationStore = %q, want none", got)
	}
}

func TestGetStoreNamesTheSnapStoreForAnExecutableInsideASnapFromTheStore(t *testing.T) {
	root := t.TempDir()
	folder := filepath.Join(root, "snap", "numen-md", "12")
	env := newEnv(map[string]string{"SNAP": folder, "SNAP_NAME": "numen-md", "SNAP_REVISION": "12"})
	got := getInstallationStore(installation{lookupEnv: env, executable: filepath.Join(folder, "bin", "numen-notes")})
	if got != snapStore {
		t.Errorf("getInstallationStore = %q, want %q", got, snapStore)
	}
}

func TestGetStoreNamesNoStoreForASnapInstalledFromAFile(t *testing.T) {
	root := t.TempDir()
	folder := filepath.Join(root, "snap", "numen", "x1")
	env := newEnv(map[string]string{"SNAP": folder, "SNAP_NAME": "numen", "SNAP_REVISION": "x1"})
	got := getInstallationStore(installation{lookupEnv: env, executable: filepath.Join(folder, "bin", "numen-notes")})
	if got != "" {
		t.Errorf("getInstallationStore = %q, want none", got)
	}
}

func TestGetStoreNamesNoStoreForAnExecutableThatInheritedTheEnvironmentOfASnap(t *testing.T) {
	root := t.TempDir()
	folder := filepath.Join(root, "snap", "editor", "7")
	env := newEnv(map[string]string{"SNAP": folder, "SNAP_NAME": "editor", "SNAP_REVISION": "7"})
	got := getInstallationStore(installation{lookupEnv: env, executable: filepath.Join(root, "usr", "bin", "numen-notes")})
	if got != "" {
		t.Errorf("getInstallationStore = %q, want none", got)
	}
}

func TestGetStoreNamesNoStoreForASnapWithoutAFolderANameOrARevision(t *testing.T) {
	root := t.TempDir()
	folder := filepath.Join(root, "snap", "numen-md", "12")
	executable := filepath.Join(folder, "bin", "numen-notes")
	for _, vars := range []map[string]string{
		{"SNAP": "", "SNAP_NAME": "numen-md", "SNAP_REVISION": "12"},
		{"SNAP": folder, "SNAP_REVISION": "12"},
		{"SNAP": folder, "SNAP_NAME": "numen-md"},
	} {
		if got := getInstallationStore(installation{lookupEnv: newEnv(vars), executable: executable}); got != "" {
			t.Errorf("getInstallationStore over %v = %q, want none", vars, got)
		}
	}
}

func TestGetStoreNamesNoStoreForAFlatpak(t *testing.T) {
	env := newEnv(map[string]string{"FLATPAK_ID": "md.numen.Numen"})
	got := getInstallationStore(installation{lookupEnv: env, executable: filepath.Join("/app", "bin", "numen-notes")})
	if got != "" {
		t.Errorf("getInstallationStore = %q, want none", got)
	}
}
