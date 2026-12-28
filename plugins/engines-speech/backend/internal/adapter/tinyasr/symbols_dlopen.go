//go:build !numen_speech_static && !windows && (!android || cgo)

package tinyasr

import "github.com/ebitengine/purego"

func openSymbols(path string) (findSymbol, error) {
	library, err := purego.Dlopen(path, purego.RTLD_NOW|purego.RTLD_LOCAL)
	if err != nil {
		return nil, err
	}
	return func(name string) (uintptr, error) { return purego.Dlsym(library, name) }, nil
}

const isLinkedIn = false
