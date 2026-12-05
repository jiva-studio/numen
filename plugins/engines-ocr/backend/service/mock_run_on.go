//go:build numen_debug

package service

import (
	"context"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/hostcall"
	"github.com/jiva-studio/numen/plugins/engines-ocr/backend/domain/settings"
	"github.com/jiva-studio/numen/plugins/engines-ocr/backend/internal/adapter/engine"
	"github.com/jiva-studio/numen/plugins/engines-ocr/backend/usecase/engines"
)

// chooseOpener returns the opener of the mock recognizer while the host runs the plugin on mock engines, and
// the opener it is given otherwise.
func chooseOpener(normal engines.Opener) engines.Opener {
	if !hostcall.IsMockRun() {
		return normal
	}
	return func(context.Context, settings.Config) (engines.Recognizer, error) {
		return engine.MockRecognizer{}, nil
	}
}
