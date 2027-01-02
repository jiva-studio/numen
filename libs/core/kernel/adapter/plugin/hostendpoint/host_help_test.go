package hostendpoint

import (
	"context"
	"errors"
	"testing"

	"connectrpc.com/connect"

	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
)

type oneTopicHelp struct{ err error }

func (h oneTopicHelp) ListHelpTopics(context.Context) []plugin.HelpTopic {
	return []plugin.HelpTopic{{PluginID: "org.example.tides", PluginName: "Tides", ID: "ports", Title: "Ports", Description: "Pick a port.", IsEnabled: true}}
}

func (h oneTopicHelp) ReadHelpTopic(ctx context.Context, _, _ string) (plugin.HelpText, error) {
	if h.err != nil {
		return plugin.HelpText{}, h.err
	}
	return plugin.HelpText{Topic: h.ListHelpTopics(ctx)[0], Text: "Tap a port."}, nil
}

func newHelpEndpoint(help HelpCalls) *helpEndpoint {
	host := newCallers().asCallers()
	host.Help = help
	return &helpEndpoint{endpoint: &Endpoint{callers: host}}
}

func TestHelpServiceReturnsTheTopicsAndTheText(t *testing.T) {
	endpoint := newHelpEndpoint(oneTopicHelp{})

	list, err := endpoint.ListHelpTopics(t.Context(), authorizeAsA(connect.NewRequest(&v1.ListHelpTopicsRequest{})))
	if err != nil {
		t.Fatal(err)
	}
	read, err := endpoint.ReadHelpTopic(t.Context(), authorizeAsA(connect.NewRequest(&v1.ReadHelpTopicRequest{PluginId: "org.example.tides", TopicId: "ports"})))
	if err != nil {
		t.Fatal(err)
	}

	topics := list.Msg.GetTopics()
	if len(topics) != 1 || topics[0].GetPluginName() != "Tides" || topics[0].GetTopicId() != "ports" || !topics[0].GetIsEnabled() {
		t.Errorf("topics %v", topics)
	}
	if read.Msg.GetText() != "Tap a port." || read.Msg.GetTopic().GetPluginId() != "org.example.tides" {
		t.Errorf("read %v", read.Msg)
	}
}

func TestHelpServiceAnswersAnUnknownTopicWithNotFound(t *testing.T) {
	endpoint := newHelpEndpoint(oneTopicHelp{err: plugin.ErrNoHelpTopic})

	read, err := endpoint.ReadHelpTopic(t.Context(), authorizeAsA(connect.NewRequest(&v1.ReadHelpTopicRequest{})))

	if err != nil || read.Msg.GetError() != v1.ErrorCode_ERROR_CODE_NOT_FOUND {
		t.Errorf("read %v and %v, want NOT_FOUND", read, err)
	}
}

func TestHelpServiceFailures(t *testing.T) {
	ctx := t.Context()
	read := func(endpoint *helpEndpoint, req *connect.Request[v1.ReadHelpTopicRequest]) error {
		_, err := endpoint.ReadHelpTopic(ctx, req)
		return err
	}
	request := func() *connect.Request[v1.ReadHelpTopicRequest] {
		return connect.NewRequest(&v1.ReadHelpTopicRequest{})
	}
	for name, one := range map[string]struct {
		err  error
		code connect.Code
	}{
		"no token":      {read(newHelpEndpoint(oneTopicHelp{}), request()), connect.CodeUnauthenticated},
		"no help":       {read(newHelpEndpoint(nil), authorizeAsA(request())), connect.CodeUnavailable},
		"other failure": {read(newHelpEndpoint(oneTopicHelp{err: errors.New("disk")}), authorizeAsA(request())), connect.CodeInternal},
	} {
		if connect.CodeOf(one.err) != one.code {
			t.Errorf("%s: %v, want %s", name, one.err, one.code)
		}
	}
}
