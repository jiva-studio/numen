//go:build android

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

// errNoLocalModel is the answer of the local source on Android, which has no ONNX runtime: the phone embeds through
// a connection.
var errNoLocalModel = errors.New("this device runs no local model; choose a connection")

func openLocal(*server.Server, host.InferenceQueue, *modelprocess.ModelSessions) ports.OpenEmbedder {
	return func(context.Context, model.ModelInfo, model.LocalModel) (ports.Embedder, error) {
		return nil, errNoLocalModel
	}
}
