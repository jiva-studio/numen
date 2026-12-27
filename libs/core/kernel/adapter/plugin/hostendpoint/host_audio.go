package hostendpoint

import (
	"context"
	"errors"

	"connectrpc.com/connect"

	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
	"github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1/numenv1connect"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/audio"
)

var errNoAudio = errors.New("the host keeps no audio sessions")

// AudioReads streams the sound of an audio session to the plugin the core routed the call that names it to. It
// returns audio.ErrNoSession and audio.ErrNotRouted where they apply.
type AudioReads interface {
	ExecuteRead(ctx context.Context, pluginID, id string, send func(audio.Chunk) error) error
}

// audioEndpoint answers HostAudioService for the plugins that call the host.
type audioEndpoint struct {
	endpoint *Endpoint
}

var _ numenv1connect.HostAudioServiceHandler = (*audioEndpoint)(nil)

// ReadAudio streams the chunks of the session to the plugin the session is routed to, until the session is closed.
func (e *audioEndpoint) ReadAudio(
	ctx context.Context, req *connect.Request[v1.ReadAudioRequest], stream *connect.ServerStream[v1.ReadAudioResponse],
) error {
	pluginID, err := e.endpoint.Authenticate(req.Header().Get("Authorization"))
	if err != nil {
		return err
	}
	reads := e.endpoint.callers.Lent.GetPluginAudio()
	if reads == nil {
		return connect.NewError(connect.CodeUnavailable, errNoAudio)
	}
	err = reads.ExecuteRead(ctx, pluginID, req.Msg.GetSourceId(), func(chunk audio.Chunk) error {
		return stream.Send(&v1.ReadAudioResponse{Chunk: chunk.Data, Format: string(chunk.Format)})
	})
	switch {
	case err == nil:
		return nil
	case errors.Is(err, audio.ErrNoSession):
		return connect.NewError(connect.CodeNotFound, err)
	case errors.Is(err, audio.ErrNotRouted):
		return connect.NewError(connect.CodePermissionDenied, err)
	case ctx.Err() != nil:
		return connect.NewError(connect.CodeCanceled, ctx.Err())
	}
	return err
}
