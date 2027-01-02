package host

import (
	"context"
	"fmt"

	"connectrpc.com/connect"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/hostcall"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/internal/transport"
	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
	"github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1/numenv1connect"
)

// HelpTopic is one topic of the help of an installed plugin.
type HelpTopic struct {
	PluginID   string
	PluginName string
	// ID names the topic in its plugin.
	ID          string
	Title       string
	Description string
	// IsEnabled reports whether the plugin of the topic is enabled.
	IsEnabled bool
}

// HelpText is one topic of the help with its Markdown text.
type HelpText struct {
	Topic HelpTopic
	Text  string
}

// HelpClient calls HostHelpService, which needs vault:read and no vault.
type HelpClient struct {
	help numenv1connect.HostHelpServiceClient
}

// NewHelpClient returns the client of the host at the endpoint.
func NewHelpClient(endpoint hostcall.Endpoint) *HelpClient {
	client := numenv1connect.NewHostHelpServiceClient(transport.GetHTTPClient(), endpoint.BaseURL, transport.BuildOptions(endpoint)...)
	return &HelpClient{help: client}
}

// ListHelpTopics returns the topics of the help of the installed plugins, without their texts.
func (c *HelpClient) ListHelpTopics(ctx context.Context) ([]HelpTopic, error) {
	res, err := c.help.ListHelpTopics(ctx, connect.NewRequest(&v1.ListHelpTopicsRequest{}))
	if err != nil {
		return nil, readHelpCallError(err)
	}
	var topics []HelpTopic
	for _, topic := range res.Msg.GetTopics() {
		topics = append(topics, newHelpTopic(topic))
	}
	return topics, nil
}

// ReadHelpTopic returns the topic topicID of the plugin pluginID with its text. A topic no installed
// plugin has is ErrNotExist.
func (c *HelpClient) ReadHelpTopic(ctx context.Context, pluginID, topicID string) (HelpText, error) {
	res, err := c.help.ReadHelpTopic(ctx, connect.NewRequest(&v1.ReadHelpTopicRequest{PluginId: pluginID, TopicId: topicID}))
	if err != nil {
		return HelpText{}, readHelpCallError(err)
	}
	switch code := res.Msg.GetError(); code {
	case v1.ErrorCode_ERROR_CODE_UNSPECIFIED:
		return HelpText{Topic: newHelpTopic(res.Msg.GetTopic()), Text: res.Msg.GetText()}, nil
	case v1.ErrorCode_ERROR_CODE_NOT_FOUND:
		return HelpText{}, ErrNotExist
	default:
		return HelpText{}, fmt.Errorf("host: rejected with code %s", code)
	}
}

func readHelpCallError(err error) error {
	if connect.CodeOf(err) == connect.CodePermissionDenied {
		return fmt.Errorf("%w: %w", ErrPermissionDenied, err)
	}
	return err
}

func newHelpTopic(topic *v1.HelpTopic) HelpTopic {
	return HelpTopic{
		PluginID: topic.GetPluginId(), PluginName: topic.GetPluginName(), ID: topic.GetTopicId(),
		Title: topic.GetTitle(), Description: topic.GetDescription(), IsEnabled: topic.GetIsEnabled(),
	}
}
