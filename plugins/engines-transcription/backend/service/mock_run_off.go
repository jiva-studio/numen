//go:build !numen_debug

package service

import "github.com/jiva-studio/numen/plugins/engines-transcription/backend/usecase/model"

func chooseOpener(normal model.Opener) model.Opener { return normal }
