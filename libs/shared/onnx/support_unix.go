//go:build darwin || freebsd || linux || netbsd

package onnx

import (
	"os"

	"github.com/ebitengine/purego"
)

func preloadCppRuntime() {
	home, err := os.UserHomeDir()
	if err != nil {
		home = ""
	}
	directories := GetLibraryDirectories(os.Getenv("LD_LIBRARY_PATH"), home)
	// gomutants:disable-next-line RANGE_BREAK reason="Preloading shared libraries into the global linker namespace is a platform side effect."
	for _, p := range FindInstalled(directories, "libstdc++.so", "*-gcc-*-lib") {
		// gomutants:disable-next-line INVERT_BITWISE,CONDITIONALS_NEGATION,BRANCH_IF reason="Preloading shared libraries into the global linker namespace is a platform side effect."
		if _, err := purego.Dlopen(p, purego.RTLD_NOW|purego.RTLD_GLOBAL); err == nil {
			return
		}
	}
}

// OpenLibrary opens a dynamic library with the platform dynamic loader.
func OpenLibrary(name string) (uintptr, error) {
	return purego.Dlopen(name, purego.RTLD_NOW|purego.RTLD_GLOBAL)
}

func findSymbol(handle uintptr, name string) (uintptr, error) {
	return purego.Dlsym(handle, name)
}
