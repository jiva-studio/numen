//go:build android && !cgo

package service

import (
	"context"
	"errors"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	modelprocess "github.com/jiva-studio/numen/libs/plugin/sdk-go/process"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/server"
	"github.com/jiva-studio/numen/plugins/engines-embeddings/backend/domain/model"
	"github.com/jiva-studio/numen/plugins/engines-embeddings/backend/ports"
)

var errNoLocalModel = errors.New("a build without cgo runs no local model")

func openLocal(*server.Server, host.InferenceQueue, *modelprocess.ModelSessions) ports.OpenEmbedder {
	return func(context.Context, model.ModelInfo, model.LocalModel) (ports.Embedder, error) {
		return nil, errNoLocalModel
	}
}
