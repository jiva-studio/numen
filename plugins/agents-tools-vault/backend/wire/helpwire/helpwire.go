// Package helpwire calls the help use case with the messages of the help tool.
package helpwire

import (
	"context"
	"errors"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/plugins/agents-tools-vault/backend/api"
	"github.com/jiva-studio/numen/plugins/agents-tools-vault/backend/usecase/help"
)

const noMatchMessage = "No topic matches the query. These are all topics."

// SearchHelp returns the topics a query finds, or, given an id, that topic with its text.
func SearchHelp(ctx context.Context, u *help.UseCase, in api.HelpSearchInput) (api.HelpSearchOutput, error) {
	if in.ID != "" {
		return readTopic(ctx, u, in)
	}
	found, err := u.Search(ctx, in.Query, in.Offset)
	if err != nil {
		return api.HelpSearchOutput{}, err
	}
	out := api.HelpSearchOutput{Message: "", Topics: nil, Total: found.Total, NextOffset: found.NextOffset, Topic: nil, Text: ""}
	if found.IsEveryTopic && in.Query != "" {
		out.Message = noMatchMessage
	}
	for _, topic := range found.Topics {
		out.Topics = append(out.Topics, newTopic(topic))
	}
	return out, nil
}

func readTopic(ctx context.Context, u *help.UseCase, in api.HelpSearchInput) (api.HelpSearchOutput, error) {
	if in.Query != "" {
		return api.HelpSearchOutput{}, errors.New("give query or id, not both")
	}
	read, err := u.Read(ctx, in.ID)
	if err != nil {
		return api.HelpSearchOutput{}, err
	}
	topic := newTopic(read.Topic)
	return api.HelpSearchOutput{Message: "", Topics: nil, Total: 0, NextOffset: 0, Topic: &topic, Text: read.Text}, nil
}

func newTopic(topic host.HelpTopic) api.HelpTopic {
	return api.HelpTopic{
		ID: topic.PluginID + "/" + topic.ID, PluginName: topic.PluginName,
		Title: topic.Title, Description: topic.Description, IsEnabled: topic.IsEnabled,
	}
}
