package host_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	"connectrpc.com/connect"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/hostcall"
	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
	"github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1/numenv1connect"
)

type helpHost struct {
	numenv1connect.UnimplementedHostHelpServiceHandler
	status *connect.Error
}

func newTidesTopic() *v1.HelpTopic {
	return &v1.HelpTopic{PluginId: "org.example.tides", PluginName: "Tides", TopicId: "ports", Title: "Ports", Description: "Pick a port.", IsEnabled: true}
}

func (h *helpHost) ListHelpTopics(context.Context, *connect.Request[v1.ListHelpTopicsRequest]) (*connect.Response[v1.ListHelpTopicsResponse], error) {
	if h.status != nil {
		return nil, h.status
	}
	return connect.NewResponse(&v1.ListHelpTopicsResponse{Topics: []*v1.HelpTopic{newTidesTopic()}}), nil
}

func (h *helpHost) ReadHelpTopic(_ context.Context, req *connect.Request[v1.ReadHelpTopicRequest]) (*connect.Response[v1.ReadHelpTopicResponse], error) {
	if req.Msg.GetPluginId() != "org.example.tides" || req.Msg.GetTopicId() != "ports" {
		return connect.NewResponse(&v1.ReadHelpTopicResponse{Error: v1.ErrorCode_ERROR_CODE_NOT_FOUND}), nil
	}
	return connect.NewResponse(&v1.ReadHelpTopicResponse{Topic: newTidesTopic(), Text: "Tap a port."}), nil
}

func dialHelp(t *testing.T, h *helpHost) *host.HelpClient {
	t.Helper()
	mux := http.NewServeMux()
	mux.Handle(numenv1connect.NewHostHelpServiceHandler(h))
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	return host.NewHelpClient(hostcall.Endpoint{BaseURL: server.URL, Token: "token"})
}

func TestHelpClientReadsTheTopicsAndOneText(t *testing.T) {
	client := dialHelp(t, &helpHost{})
	want := host.HelpTopic{PluginID: "org.example.tides", PluginName: "Tides", ID: "ports", Title: "Ports", Description: "Pick a port.", IsEnabled: true}

	topics, err := client.ListHelpTopics(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	read, err := client.ReadHelpTopic(t.Context(), "org.example.tides", "ports")
	if err != nil {
		t.Fatal(err)
	}

	if !slices.Equal(topics, []host.HelpTopic{want}) || read != (host.HelpText{Topic: want, Text: "Tap a port."}) {
		t.Errorf("topics %+v, read %+v", topics, read)
	}
}

func TestHelpClientMapsTheFailures(t *testing.T) {
	if _, err := dialHelp(t, &helpHost{}).ReadHelpTopic(t.Context(), "org.example.tides", "charts"); !errors.Is(err, host.ErrNotExist) {
		t.Errorf("unknown topic: %v", err)
	}
	denied := &helpHost{status: connect.NewError(connect.CodePermissionDenied, errors.New("denied"))}
	if _, err := dialHelp(t, denied).ListHelpTopics(t.Context()); !errors.Is(err, host.ErrPermissionDenied) {
		t.Errorf("no permission: %v", err)
	}
}
