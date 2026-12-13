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

// sessionProviders is the execution provider of each session. Core ML does not run the int8
// encoder: as an ML program it fails to compile, as a neural network it runs about ninety times
// slower than the CPU. The encoder takes the CPU when Core ML is asked for.
type sessionProviders struct {
	encoder, decoder, joiner, segmenter onnx.Provider
}

func getSessionProviders(cfg settings.Config) sessionProviders {
	requested := onnx.GetSessionProvider(cfg.Provider)
	encoder := requested
	if provider, err := onnx.ParseProvider(string(requested)); err == nil && provider == onnx.ProviderCoreML {
		encoder = onnx.ProviderCPU
	}
	return sessionProviders{encoder: encoder, decoder: requested, joiner: requested, segmenter: requested}
}
