package engine

import (
	"testing"

	"github.com/jiva-studio/numen/libs/shared/onnx"
)

func TestTranscriptionRunsOnTheCPUWhenCoreMLIsAskedFor(t *testing.T) {
	for _, asked := range []struct{ setting, host string }{
		{setting: "coreml"},
		{setting: "core-ml"},
		{host: "coreml"},
	} {
		t.Setenv(onnx.EnvProvider, asked.host)
		if got := getSessionProvider(asked.setting); got != onnx.ProviderCPU {
			t.Errorf("with %+v transcription runs on %s, want the CPU", asked, got)
		}
	}
}

func TestTranscriptionRunsOnAnotherProviderAskedFor(t *testing.T) {
	t.Setenv(onnx.EnvProvider, "")
	for _, asked := range []onnx.Provider{onnx.ProviderCUDA, onnx.ProviderDirectML, onnx.ProviderCPU} {
		if got := getSessionProvider(string(asked)); got != asked {
			t.Errorf("with %s asked for transcription runs on %s", asked, got)
		}
	}
	t.Setenv(onnx.EnvProvider, "cuda")
	if got := getSessionProvider(""); got != onnx.ProviderCUDA {
		t.Errorf("with CUDA named by the host transcription runs on %s", got)
	}
}
