//go:build !numen_speech_static && windows

package tinyasr

import "syscall"

func openSymbols(path string) (findSymbol, error) {
	library, err := syscall.LoadLibrary(path)
	if err != nil {
		return nil, err
	}
	return func(name string) (uintptr, error) { return syscall.GetProcAddress(library, name) }, nil
}

const isLinkedIn = false
