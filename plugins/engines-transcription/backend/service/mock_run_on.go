//go:build numen_debug

package service

import (
	"context"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/hostcall"
	"github.com/jiva-studio/numen/plugins/engines-transcription/backend/domain/settings"
	"github.com/jiva-studio/numen/plugins/engines-transcription/backend/internal/adapter/engine"
	"github.com/jiva-studio/numen/plugins/engines-transcription/backend/usecase/model"
)

func chooseOpener(normal model.Opener) model.Opener {
	if !hostcall.IsMockRun() {
		return normal
	}
	return func(context.Context, settings.Config) (model.Model, error) {
		return engine.NewMockTranscriber(), nil
	}
}

func getCommandModels() []settings.ParakeetModel {
	if hostcall.IsMockRun() {
		return []settings.ParakeetModel{settings.NewDefaultConfig().Model}
	}
	return settings.GetModels()
}
