package engine

import (
	"cmp"
	"runtime"

	"github.com/jiva-studio/numen/libs/shared/onnx"
	"github.com/jiva-studio/numen/plugins/engines-embeddings/backend/domain/model"
)

// deviceLimits is what the kind of device allows a local model. A zero value allows everything.
type deviceLimits struct {
	batchTexts int
	provider   onnx.Provider
}

// LimitToDevice returns the model with the limits of this kind of device: on a phone it runs on the CPU, one text in a
// pass.
func LimitToDevice(local model.LocalModel) model.LocalModel {
	return limitToDevice(local, getDeviceLimits(runtime.GOOS))
}

func getDeviceLimits(goos string) deviceLimits {
	// Core ML may run a model on the GPU, and iOS refuses GPU work of an app in the background.
	if goos == "android" || goos == "ios" {
		return deviceLimits{batchTexts: 1, provider: onnx.ProviderCPU}
	}
	return deviceLimits{batchTexts: 0, provider: ""}
}

func limitToDevice(local model.LocalModel, limits deviceLimits) model.LocalModel {
	if limits.batchTexts > 0 {
		local.BatchTexts = min(local.BatchTexts, limits.batchTexts)
	}
	local.Provider = cmp.Or(local.Provider, string(limits.provider))
	return local
}
