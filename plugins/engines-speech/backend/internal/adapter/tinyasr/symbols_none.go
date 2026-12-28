//go:build android && !cgo

package tinyasr

import "errors"

// On Android purego needs cgo, so a program built without it cannot call the library.
var errNoCalls = errors.New("a program for Android built without cgo has no speech library")

func openSymbols(string) (findSymbol, error) { return nil, errNoCalls }

func registerFunction(any, uintptr) {}

const isLinkedIn = false
