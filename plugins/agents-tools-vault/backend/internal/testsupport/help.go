package testsupport

import (
	"context"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
)

// Help is the help of the installed plugins: the topics in Topics, and in Texts the text of each by
// "<plugin id>/<topic id>". It returns Err from every call.
type Help struct {
	Topics []host.HelpTopic
	Texts  map[string]string
	Err    error
}

func (h *Help) ListHelpTopics(ctx context.Context) ([]host.HelpTopic, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return h.Topics, h.Err
}

func (h *Help) ReadHelpTopic(_ context.Context, pluginID, topicID string) (host.HelpText, error) {
	for _, topic := range h.Topics {
		if topic.PluginID == pluginID && topic.ID == topicID {
			return host.HelpText{Topic: topic, Text: h.Texts[pluginID+"/"+topicID]}, h.Err
		}
	}
	return host.HelpText{}, host.ErrNotExist
}
