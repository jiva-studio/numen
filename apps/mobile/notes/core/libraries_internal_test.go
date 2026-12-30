package core

import (
	"maps"
	"testing"
)

func TestTheCoreNamesTheLibrariesOfTheApplication(t *testing.T) {
	t.Parallel()
	for goos, want := range map[string]map[string]string{
		"android": {"onnxruntime": "libonnxruntime.so"},
		"ios":     {"onnxruntime": "@rpath/onnxruntime.framework/onnxruntime"},
		"darwin":  nil,
		"linux":   nil,
	} {
		if got := getShippedLibraries(goos); !maps.Equal(got, want) {
			t.Errorf("getShippedLibraries(%q) = %v, want %v", goos, got, want)
		}
	}
}
