package engine

import (
	"testing"

	"github.com/jiva-studio/numen/libs/shared/onnx"
	"github.com/jiva-studio/numen/plugins/engines-transcription/backend/domain/settings"
)

func TestTheEncoderRunsOnTheCPUWhenCoreMLIsAskedFor(t *testing.T) {
	for _, asked := range []struct{ setting, host string }{
		{setting: "coreml"},
		{setting: "core-ml"},
		{host: "coreml"},
	} {
		t.Setenv(onnx.EnvProvider, asked.host)
		cfg := settings.NewDefaultConfig()
		cfg.Provider = asked.setting
		got := getSessionProviders(cfg)
		if got.encoder != onnx.ProviderCPU {
			t.Errorf("with %+v the encoder runs on %s, want the CPU", asked, got.encoder)
		}
	}
}

func TestTheOtherModelsRunOnTheProviderAskedFor(t *testing.T) {
	t.Setenv(onnx.EnvProvider, "")
	for _, asked := range []onnx.Provider{onnx.ProviderCoreML, onnx.ProviderCUDA, onnx.ProviderCPU} {
		cfg := settings.NewDefaultConfig()
		cfg.Provider = string(asked)
		got := getSessionProviders(cfg)
		if got.decoder != asked || got.joiner != asked || got.segmenter != asked {
			t.Errorf("with %s asked for the sessions run on %+v", asked, got)
		}
	}
}

func TestTheEncoderRunsOnAGPUProviderAskedFor(t *testing.T) {
	t.Setenv(onnx.EnvProvider, "cuda")
	if got := getSessionProviders(settings.NewDefaultConfig()); got.encoder != onnx.ProviderCUDA {
		t.Errorf("with CUDA asked for the encoder runs on %s", got.encoder)
	}
}
