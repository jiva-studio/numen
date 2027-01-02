// Package help serves HostHelpService, the help of the installed plugins.
package help

import (
	"context"
	"errors"
	"net/http"

	"connectrpc.com/connect"

	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
	"github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1/numenv1connect"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/pluginhelp"
)

var errNoHelp = errors.New("the host reads no help")

// Calls is what a plugin may read of the help of the installed plugins.
type Calls interface {
	ListHelpTopics(ctx context.Context) []plugin.HelpTopic
	// ReadHelpTopic returns plugin.ErrNoHelpTopic for a topic no installed plugin has.
	ReadHelpTopic(ctx context.Context, pluginID, topicID string) (plugin.HelpText, error)
}

// UseCases serves Calls with the use cases that list the topics and read one.
type UseCases struct {
	List *pluginhelp.ListTopics
	Read *pluginhelp.ReadTopic
}

func (u UseCases) ListHelpTopics(ctx context.Context) []plugin.HelpTopic {
	return u.List.Execute(ctx)
}

func (u UseCases) ReadHelpTopic(ctx context.Context, pluginID, topicID string) (plugin.HelpText, error) {
	return u.Read.Execute(ctx, pluginID, topicID)
}

// Authority tells which plugin made a call.
type Authority interface {
	Authenticate(header string) (string, error)
}

// Lent gives the help the host lends, nil while it lends none.
type Lent interface {
	GetPluginHelp() Calls
}

// Mount serves HostHelpService on mux.
func Mount(mux *http.ServeMux, auth Authority, lent Lent, gate connect.HandlerOption) {
	mux.Handle(numenv1connect.NewHostHelpServiceHandler(&endpoint{auth: auth, lent: lent}, gate))
}

type endpoint struct {
	auth Authority
	lent Lent
}

var _ numenv1connect.HostHelpServiceHandler = (*endpoint)(nil)

func (e *endpoint) begin(header http.Header) (Calls, error) {
	if _, err := e.auth.Authenticate(header.Get("Authorization")); err != nil {
		return nil, err
	}
	calls := e.lent.GetPluginHelp()
	if calls == nil {
		return nil, connect.NewError(connect.CodeUnavailable, errNoHelp)
	}
	return calls, nil
}

// ListHelpTopics lists the topics of the help of the installed plugins.
func (e *endpoint) ListHelpTopics(
	ctx context.Context, req *connect.Request[v1.ListHelpTopicsRequest],
) (*connect.Response[v1.ListHelpTopicsResponse], error) {
	calls, err := e.begin(req.Header())
	if err != nil {
		return nil, err
	}
	res := &v1.ListHelpTopicsResponse{}
	for _, topic := range calls.ListHelpTopics(ctx) {
		res.Topics = append(res.Topics, newWireHelpTopic(topic))
	}
	return connect.NewResponse(res), nil
}

// ReadHelpTopic answers ERROR_CODE_NOT_FOUND for a topic no plugin has for the application.
func (e *endpoint) ReadHelpTopic(
	ctx context.Context, req *connect.Request[v1.ReadHelpTopicRequest],
) (*connect.Response[v1.ReadHelpTopicResponse], error) {
	calls, err := e.begin(req.Header())
	if err != nil {
		return nil, err
	}
	read, err := calls.ReadHelpTopic(ctx, req.Msg.GetPluginId(), req.Msg.GetTopicId())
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
