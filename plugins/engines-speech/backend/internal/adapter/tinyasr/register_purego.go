//go:build !android || cgo

package tinyasr

import "github.com/ebitengine/purego"

func registerFunction(function any, address uintptr) { purego.RegisterFunc(function, address) }
