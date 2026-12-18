package container

import (
	"github.com/jiva-studio/numen/libs/core/kernel/adapter/audioinput"
	"github.com/jiva-studio/numen/libs/core/kernel/adapter/plugin/hostendpoint"
	audiousecase "github.com/jiva-studio/numen/libs/core/kernel/usecase/audio"
)

// GetPluginEndpoint returns the host services the plugins call, which read what is lent at each call.
func GetPluginEndpoint(endpoints *PluginEndpoints) *hostendpoint.Services {
	return hostendpoint.NewServices(endpoints.lender.Get)
}

// OpenAudioInput returns the input of the audio sessions a platform records outside the window protocol.
func OpenAudioInput(endpoints *PluginEndpoints) *audioinput.Input {
	sessions := endpoints.audio
	return audioinput.NewInput(
		audiousecase.NewOpenAudio(sessions), audiousecase.NewWriteAudio(sessions),
		audiousecase.NewCloseAudio(sessions), audiousecase.NewCloseAllAudio(sessions),
	)
}
