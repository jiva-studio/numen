//go:build !numen_debug

package app

import (
	"flag"
	"net/http"
	"testing"

	"github.com/jiva-studio/numen/apps/desktop/internal/windowframe"
	"github.com/jiva-studio/numen/libs/core/kernel/container"
)

func TestDebugOffStubs(t *testing.T) {
	opts := NewOptions()
	fs := flag.NewFlagSet("test", flag.ContinueOnError)
	RegisterDebugFlags(fs, opts)

	d := &opts.Debug
	if err := d.apply(func(string) {}, container.NewResources()); err != nil {
		t.Errorf("apply() = %v, want nil", err)
	}
	if err := d.ensureVault(container.Config{}, container.NewResources(), ""); err != nil {
		t.Errorf("ensureVault() = %v, want nil", err)
	}
	if d.isServingHTTP() {
		t.Error("isServingHTTP() = true, want false")
	}
	if err := d.serveHTTP(t.Context(), container.NewResources(), nil, http.NotFoundHandler()); err != nil {
		t.Errorf("serveHTTP() = %v, want nil", err)
	}
	f := &windowframe.Frame{}
	if got := d.getFrame(f); got != f {
		t.Errorf("getFrame() = %v, want original frame", got)
	}
}
