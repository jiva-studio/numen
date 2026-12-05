//go:build numen_debug

package service

import (
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/hostcall"
	"github.com/jiva-studio/numen/plugins/tools-proofreading/backend/internal/adapter/model"
)

func chooseCompleter(normal model.Completer) model.Completer {
	if !hostcall.IsMockRun() {
		return normal
	}
	return model.WithMock(normal)
}
