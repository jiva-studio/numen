package store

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

func TestDetectNamesNoStoreForAnInstallFromTheReleasePage(t *testing.T) {
	root := t.TempDir()
	got := detect(machine{root: root, lookupEnv: newEnv(nil), executable: filepath.Join(root, "opt", "numen", "numen")})
	if got != "" {
		t.Errorf("detect = %q, want none", got)
	}
}

func TestDetectNamesTheMicrosoftStoreForAnExecutableInsideItsPackage(t *testing.T) {
	root := t.TempDir()
	pkg := filepath.Join(root, "WindowsApps", "Numen_1.0.0.0_x64")
	got := detect(machine{root: root, lookupEnv: newEnv(nil), executable: filepath.Join(pkg, "numen.exe"), packagePath: pkg})
	if got != microsoftStore {
		t.Errorf("detect = %q, want %q", got, microsoftStore)
	}
}

func TestDetectNamesNoStoreForAnExecutableThatInheritedAPackageIdentity(t *testing.T) {
	root := t.TempDir()
	pkg := filepath.Join(root, "WindowsApps", "Other_1.0.0.0_x64")
	got := detect(machine{root: root, lookupEnv: newEnv(nil), executable: filepath.Join(root, "Numen", "numen.exe"), packagePath: pkg})
	if got != "" {
		t.Errorf("detect = %q, want none", got)
	}
}

func TestDetectNamesTheSnapStoreForAnExecutableInsideTheSnap(t *testing.T) {
	root := t.TempDir()
	folder := filepath.Join(root, "snap", "numen-md", "12")
	env := newEnv(map[string]string{"SNAP": folder, "SNAP_NAME": "numen-md"})
	got := detect(machine{root: root, lookupEnv: env, executable: filepath.Join(folder, "bin", "numen")})
	if got != snap {
		t.Errorf("detect = %q, want %q", got, snap)
	}
}

func TestDetectNamesNoStoreForAnExecutableThatInheritedTheEnvironmentOfASnap(t *testing.T) {
	root := t.TempDir()
	folder := filepath.Join(root, "snap", "editor", "7")
	env := newEnv(map[string]string{"SNAP": folder, "SNAP_NAME": "editor"})
	got := detect(machine{root: root, lookupEnv: env, executable: filepath.Join(root, "usr", "bin", "numen")})
	if got != "" {
		t.Errorf("detect = %q, want none", got)
	}
}

func TestDetectNamesNoStoreForAnEmptySnapOrOneWithoutAName(t *testing.T) {
	root := t.TempDir()
	folder := filepath.Join(root, "snap", "numen-md", "12")
	executable := filepath.Join(folder, "bin", "numen")
	for _, vars := range []map[string]string{{"SNAP": "", "SNAP_NAME": "numen-md"}, {"SNAP": folder}} {
		if got := detect(machine{root: root, lookupEnv: newEnv(vars), executable: executable}); got != "" {
			t.Errorf("detect over %v = %q, want none", vars, got)
		}
	}
}

func TestDetectNamesFlatpakWhenTheSandboxHoldsItsInfoFile(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, ".flatpak-info"), []byte("[Application]\nname=md.numen.Numen\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	got := detect(machine{root: root, lookupEnv: newEnv(map[string]string{"FLATPAK_ID": "md.numen.Numen"}), executable: filepath.Join(root, "app", "bin", "numen")})
	if got != flatpak {
		t.Errorf("detect = %q, want %q", got, flatpak)
	}
}

func TestDetectNamesNoStoreForAFlatpakIDWithoutTheInfoFile(t *testing.T) {
	root := t.TempDir()
	got := detect(machine{root: root, lookupEnv: newEnv(map[string]string{"FLATPAK_ID": "md.numen.Numen"}), executable: filepath.Join(root, "usr", "bin", "numen")})
	if got != "" {
		t.Errorf("detect = %q, want none", got)
	}
}
