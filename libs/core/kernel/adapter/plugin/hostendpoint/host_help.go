package hostendpoint

import (
	"context"
	"errors"
	"net/http"

	"connectrpc.com/connect"

	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
	"github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1/numenv1connect"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
)

var errNoHelp = errors.New("the host reads no help")

// helpEndpoint answers HostHelpService.
type helpEndpoint struct {
	endpoint *Endpoint
}

var _ numenv1connect.HostHelpServiceHandler = (*helpEndpoint)(nil)

func (e *helpEndpoint) begin(header http.Header) (HelpCalls, error) {
	if _, err := e.endpoint.Authenticate(header.Get("Authorization")); err != nil {
		return nil, err
	}
	if e.endpoint.callers.Help == nil {
		return nil, connect.NewError(connect.CodeUnavailable, errNoHelp)
	}
	return e.endpoint.callers.Help, nil
}

// ListHelpTopics lists the topics of the help of the installed plugins.
func (e *helpEndpoint) ListHelpTopics(
	ctx context.Context, req *connect.Request[v1.ListHelpTopicsRequest],
) (*connect.Response[v1.ListHelpTopicsResponse], error) {
	help, err := e.begin(req.Header())
	if err != nil {
		return nil, err
	}
	res := &v1.ListHelpTopicsResponse{}
	for _, topic := range help.ListHelpTopics(ctx) {
		res.Topics = append(res.Topics, newWireHelpTopic(topic))
	}
	return connect.NewResponse(res), nil
}

// ReadHelpTopic answers ERROR_CODE_NOT_FOUND for a topic no plugin has for the application.
func (e *helpEndpoint) ReadHelpTopic(
	ctx context.Context, req *connect.Request[v1.ReadHelpTopicRequest],
) (*connect.Response[v1.ReadHelpTopicResponse], error) {
	help, err := e.begin(req.Header())
	if err != nil {
		return nil, err
	}
	read, err := help.ReadHelpTopic(ctx, req.Msg.GetPluginId(), req.Msg.GetTopicId())
	if errors.Is(err, plugin.ErrNoHelpTopic) {
		return connect.NewResponse(&v1.ReadHelpTopicResponse{Error: v1.ErrorCode_ERROR_CODE_NOT_FOUND}), nil
	}
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, err)
	}
	return connect.NewResponse(&v1.ReadHelpTopicResponse{Topic: newWireHelpTopic(read.Topic), Text: read.Text}), nil
}

func newWireHelpTopic(topic plugin.HelpTopic) *v1.HelpTopic {
	return &v1.HelpTopic{
		PluginId: topic.PluginID, PluginName: topic.PluginName, TopicId: topic.ID,
		Title: topic.Title, Description: topic.Description, IsEnabled: topic.IsEnabled,
	}
}
