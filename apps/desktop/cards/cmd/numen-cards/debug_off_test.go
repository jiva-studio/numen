//go:build !numen_debug

package main

import (
	"flag"
	"net/http"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/container"
)

func TestDebugOffStubs(t *testing.T) {
	var opts debugOptions
	fs := flag.NewFlagSet("test", flag.ContinueOnError)
	registerDebugFlags(fs, &opts)

	if err := opts.registerVault(container.Config{}, container.NewResources()); err != nil {
		t.Errorf("registerVault() = %v, want nil", err)
	}
	if opts.isServingHTTP() {
		t.Error("isServingHTTP() = true, want false")
	}
	if err := opts.serveHTTP(t.Context(), container.NewResources(), http.NotFoundHandler()); err != nil {
		t.Errorf("serveHTTP() = %v, want nil", err)
	}
}
