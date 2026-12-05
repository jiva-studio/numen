//go:build numen_debug

package service

import (
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/hostcall"
	"github.com/jiva-studio/numen/plugins/engines-embeddings/backend/internal/adapter/mockembedder"
)

func chooseLocalModel(normal localModel) localModel {
	if !hostcall.IsMockRun() {
		return normal
	}
	return localModel{catalog: mockembedder.Catalog{}, open: mockembedder.GetOpenerFromEnvironment().Open}
}
