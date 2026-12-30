//go:build !android || cgo

package service

import (
	"cmp"

	"github.com/jiva-studio/numen/libs/shared/onnx"
	"github.com/jiva-studio/numen/plugins/engines-embeddings/backend/domain/model"
)

// deviceLimits is what the kind of device allows a local model. A zero value allows everything.
type deviceLimits struct {
	batchTexts int
	provider   onnx.Provider
}

func getDeviceLimits(goos string) deviceLimits {
	if goos == "android" {
		return deviceLimits{batchTexts: 1, provider: ""}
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
