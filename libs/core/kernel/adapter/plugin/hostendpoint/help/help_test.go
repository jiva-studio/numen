package help_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"connectrpc.com/connect"

	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
	"github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1/numenv1connect"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/plugin/hostendpoint/help"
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

type tokenA struct{}

func (tokenA) Authenticate(header string) (string, error) {
	if header != "Bearer token-a" {
		return "", connect.NewError(connect.CodeUnauthenticated, errors.New("unknown token"))
	}
	return "org.example.caller", nil
}

type lentHelp struct{ calls help.Calls }

func (l lentHelp) GetPluginHelp() help.Calls { return l.calls }

func newHelpClient(t *testing.T, calls help.Calls) numenv1connect.HostHelpServiceClient {
	t.Helper()
	mux := http.NewServeMux()
	help.Mount(mux, tokenA{}, lentHelp{calls: calls}, connect.WithHandlerOptions())
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	return numenv1connect.NewHostHelpServiceClient(server.Client(), server.URL)
}

func authorizeAsA[T any](req *connect.Request[T]) *connect.Request[T] {
	req.Header().Set("Authorization", "Bearer token-a")
	return req
}

func TestHelpServiceReturnsTheTopicsAndTheText(t *testing.T) {
	endpoint := newHelpClient(t, oneTopicHelp{})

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
	endpoint := newHelpClient(t, oneTopicHelp{err: plugin.ErrNoHelpTopic})

	read, err := endpoint.ReadHelpTopic(t.Context(), authorizeAsA(connect.NewRequest(&v1.ReadHelpTopicRequest{})))

	if err != nil || read.Msg.GetError() != v1.ErrorCode_ERROR_CODE_NOT_FOUND {
		t.Errorf("read %v and %v, want NOT_FOUND", read, err)
	}
}

func TestHelpServiceFailures(t *testing.T) {
	ctx := t.Context()
	read := func(endpoint numenv1connect.HostHelpServiceClient, req *connect.Request[v1.ReadHelpTopicRequest]) error {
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
		"no token":      {read(newHelpClient(t, oneTopicHelp{}), request()), connect.CodeUnauthenticated},
		"no help":       {read(newHelpClient(t, nil), authorizeAsA(request())), connect.CodeUnavailable},
		"other failure": {read(newHelpClient(t, oneTopicHelp{err: errors.New("disk")}), authorizeAsA(request())), connect.CodeInternal},
	} {
		if connect.CodeOf(one.err) != one.code {
			t.Errorf("%s: %v, want %s", name, one.err, one.code)
		}
	}
}
