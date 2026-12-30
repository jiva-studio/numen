//go:build !android || cgo

package service

import (
	"testing"

	"github.com/jiva-studio/numen/libs/shared/onnx"
	"github.com/jiva-studio/numen/plugins/engines-embeddings/backend/domain/model"
)

func TestAPhoneEmbedsOneTextInAPassOnTheCPU(t *testing.T) {
	t.Parallel()
	for goos, want := range map[string]deviceLimits{
		"android": {batchTexts: 1, provider: onnx.ProviderCPU},
		"ios":     {batchTexts: 1, provider: onnx.ProviderCPU},
		"darwin":  {batchTexts: 0, provider: ""},
		"linux":   {batchTexts: 0, provider: ""},
	} {
		if got := getDeviceLimits(goos); got != want {
			t.Errorf("getDeviceLimits(%q) = %+v, want %+v", goos, got, want)
		}
	}
}

func TestADeviceWithABatchLimitEmbedsNoMoreTextsInAPass(t *testing.T) {
	t.Parallel()
	for _, one := range []struct{ asked, limit, want int }{{8, 0, 8}, {8, 1, 1}, {1, 4, 1}} {
		limits := deviceLimits{batchTexts: one.limit, provider: ""}
		if got := limitToDevice(model.LocalModel{BatchTexts: one.asked}, limits).BatchTexts; got != one.want {
			t.Errorf("%d texts under the limit %d: %d in a pass, want %d", one.asked, one.limit, got, one.want)
		}
	}
}

func TestADeviceSetsTheProviderOfAModelThatNamesNone(t *testing.T) {
	t.Parallel()
	limits := deviceLimits{batchTexts: 0, provider: onnx.ProviderCPU}
	for named, want := range map[string]string{"": "cpu", "coreml": "coreml"} {
		if got := limitToDevice(model.LocalModel{Provider: named}, limits).Provider; got != want {
			t.Errorf("a model on the provider %q runs on %q, want %q", named, got, want)
		}
	}
}
