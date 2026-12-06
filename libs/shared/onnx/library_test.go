package onnx

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

func TestFindLibraryReturnsTheLibraryInTheFolder(t *testing.T) {
	dir := t.TempDir()
	targetPath := filepath.Join(dir, getLibraryName(runtime.GOOS))
	if err := os.WriteFile(targetPath, []byte("a library"), 0o755); err != nil {
		t.Fatal(err)
	}
	if got := FindLibrary(dir); got != targetPath {
		t.Errorf("FindLibrary() = %q, want %q", got, targetPath)
	}
}

func TestFindLibraryOfAFolderWithoutOneIsEmpty(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, getLibraryName(runtime.GOOS)), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, folder := range []string{"", t.TempDir(), dir} {
		if got := FindLibrary(folder); got != "" {
			t.Errorf("FindLibrary(%q) = %q, want empty", folder, got)
		}
	}
}

func TestEachPlatformNamesItsLibrary(t *testing.T) {
	for goos, want := range map[string]string{"linux": "libonnxruntime.so", "darwin": "libonnxruntime.dylib", "windows": "onnxruntime.dll"} {
		if got := getLibraryName(goos); got != want {
			t.Errorf("getLibraryName(%q) = %q, want %q", goos, got, want)
		}
	}
}

func TestGetLibraryNameIsThisPlatformsName(t *testing.T) {
	if GetLibraryName() != getLibraryName(runtime.GOOS) {
		t.Errorf("GetLibraryName() = %q", GetLibraryName())
	}
}

func TestFindInstalledFindsTheFilesOnTheLoaderPath(t *testing.T) {
	dir := t.TempDir()
	home := t.TempDir()
	lib := filepath.Join(dir, "libnumenfixture.so.1")
	if err := os.WriteFile(lib, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	nixLibDir := filepath.Join(home, ".nix-profile", "lib")
	if err := os.MkdirAll(nixLibDir, 0o755); err != nil {
		t.Fatal(err)
	}
	nixLib := filepath.Join(nixLibDir, "libnumenfixture.so.2")
	if err := os.WriteFile(nixLib, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(dir, "libnumenfixture.so.d"), 0o755); err != nil {
		t.Fatal(err)
	}
	got := FindInstalled(GetLibraryDirectories(dir, home), "libnumenfixture.so", "numenfixture-*")
	if !slices.Equal(got, []string{lib, nixLib}) {
		t.Errorf("FindInstalled() = %v, want [%s %s]", got, lib, nixLib)
	}
}

func TestSortNewestFirstInsertsTheHighestVersionFirst(t *testing.T) {
	paths := []string{
		"/nix/store/aaaa-gcc-15.1.0-lib/lib/libstdc++.so.6",
		"/nix/store/aaaa-gcc-15.2.0-lib/lib/libstdc++.so.6",
		"/nix/store/bbbb-gcc-16.2.0-lib/lib/libstdc++.so.6",
		"/nix/store/cccc-gcc-9.5.0-lib/lib/libstdc++.so.6",
	}
	sortNewestFirst(paths)
	want := []string{
		"/nix/store/bbbb-gcc-16.2.0-lib/lib/libstdc++.so.6",
		"/nix/store/aaaa-gcc-15.2.0-lib/lib/libstdc++.so.6",
		"/nix/store/aaaa-gcc-15.1.0-lib/lib/libstdc++.so.6",
		"/nix/store/cccc-gcc-9.5.0-lib/lib/libstdc++.so.6",
	}
	if !slices.Equal(paths, want) {
		t.Errorf("sortNewestFirst() = %v, want %v", paths, want)
	}
}

func TestTheLibraryDirectoriesAreTheLoaderPathThenTheNixProfileThenTheSystem(t *testing.T) {
	path := strings.Join([]string{"/first", "/second"}, string(filepath.ListSeparator))
	got := GetLibraryDirectories(path, "/home/user")
	nixProfile := filepath.Join("/home/user", ".nix-profile", "lib")
	if len(got) < 4 || got[0] != "/first" || got[1] != "/second" || got[2] != nixProfile || got[len(got)-1] != "/lib" {
		t.Errorf("GetLibraryDirectories() = %v", got)
	}
	for _, dir := range GetLibraryDirectories("", "") {
		if strings.Contains(dir, ".nix-profile") {
			t.Errorf("a machine with no home lists %s", dir)
		}
	}
}
