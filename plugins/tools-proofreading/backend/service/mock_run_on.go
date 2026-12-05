//go:build numen_debug

package service

import (
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/hostcall"
	"github.com/jiva-studio/numen/plugins/tools-proofreading/backend/internal/adapter/model"
)

// chooseCompleter returns a completer that answers with the mock proofreader where the settings hold no
// connection while the host runs the plugin on mock engines, and the completer it is given otherwise.
func chooseCompleter(normal model.Completer) model.Completer {
	if !hostcall.IsMockRun() {
		return normal
	}
	return model.WithMock(normal)
}
