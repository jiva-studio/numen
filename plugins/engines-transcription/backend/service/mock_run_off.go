//go:build !numen_debug

package service

import (
	"github.com/jiva-studio/numen/plugins/engines-transcription/backend/domain/settings"
	"github.com/jiva-studio/numen/plugins/engines-transcription/backend/usecase/model"
)

func chooseOpener(normal model.Opener) model.Opener { return normal }

func getCommandModels() []settings.ParakeetModel { return settings.GetModels() }
