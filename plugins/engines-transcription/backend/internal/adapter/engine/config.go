package engine

import (
	"github.com/jiva-studio/numen/libs/shared/onnx"
	"github.com/jiva-studio/numen/plugins/engines-transcription/backend/domain/settings"
)

// The files one Parakeet export is published as.
const (
	encoderFile = "encoder.int8.onnx"
	decoderFile = "decoder.int8.onnx"
	joinerFile  = "joiner.int8.onnx"
	tokensFile  = "tokens.txt"
)

// sessionThreads is the intra-op thread count of each session. The encoder
// runs on whole stretches; the decoder, joiner and segmenter run on one small
// tensor at a time and take one thread.
type sessionThreads struct {
	encoder, decoder, joiner, segmenter int
}

func getSessionThreads(cfg settings.Config) sessionThreads {
	return sessionThreads{encoder: onnx.LimitThreads(cfg.GetThreads(onnx.GetDefaultThreads()), cfg.ThreadLimit), decoder: 1, joiner: 1, segmenter: 1}
}

// getSessionProvider returns the execution provider the sessions open on: the CPU when Core ML is
// asked for. Core ML does not run the int8 encoder: as an ML program it fails to build its
// execution plan, as a neural network it runs about ninety times slower than the CPU. The decoder,
// joiner and segmenter run on one small tensor at a time and are slower on Core ML than on the CPU.
func getSessionProvider(configured string) onnx.Provider {
	requested := onnx.GetSessionProvider(configured)
	if provider, err := onnx.ParseProvider(string(requested)); err == nil && provider == onnx.ProviderCoreML {
		return onnx.ProviderCPU
	}
	return requested
}
