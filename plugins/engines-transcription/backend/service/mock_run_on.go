//go:build numen_debug

package service

import (
	"context"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/hostcall"
	"github.com/jiva-studio/numen/plugins/engines-transcription/backend/domain/settings"
	"github.com/jiva-studio/numen/plugins/engines-transcription/backend/internal/adapter/engine"
	"github.com/jiva-studio/numen/plugins/engines-transcription/backend/usecase/model"
)

// chooseOpener returns the opener of the mock transcriber while the host runs the plugin on mock engines, and
// the opener it is given otherwise.
func chooseOpener(normal model.Opener) model.Opener {
	if !hostcall.IsMockRun() {
		return normal
	}
	return func(context.Context, settings.Config) (model.Model, error) {
		return engine.NewMockTranscriber(), nil
	}
}
