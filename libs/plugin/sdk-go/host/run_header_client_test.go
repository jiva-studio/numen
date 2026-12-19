package host_test

import (
	"context"
	"net/http/httptest"
	"testing"

	"connectrpc.com/connect"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/hostcall"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/server"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/server/servertest"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/tools"
	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
	"github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1/numenv1connect"
)

const pluginToken = "tok-tools"

// runHeaderHost is a host that keeps the Numen-Run header of every write it is sent.
type runHeaderHost struct {
	unimplementedHost
	runs []string
}

func (h *runHeaderHost) WriteFile(_ context.Context, req *connect.Request[v1.WriteFileRequest]) (*connect.Response[v1.WriteFileResponse], error) {
	h.runs = append(h.runs, req.Header().Get("Numen-Run"))
	return connect.NewResponse(&v1.WriteFileResponse{Stat: &v1.FileStat{Path: req.Msg.GetPath(), Hash: "ab12"}}), nil
}

type noteWriteIn struct {
	Path string `json:"path"`
}

type noteWriteOut struct {
	Path string `json:"path"`
}

// newToolClient serves one write tool that writes a note through the host clients, and returns the
// client an agent calls the tool with.
func newToolClient(t *testing.T, hosts *host.Host) numenv1connect.PluginToolServiceClient {
	t.Helper()
	registry := tools.New()
	err := tools.Add(registry, tools.Spec{Name: "note_write", Effect: tools.ReadWrite}, func(ctx context.Context, in noteWriteIn) (noteWriteOut, error) {
		_, err := hosts.Files.Write(ctx, in.Path, []byte("# Heat\nMeasured at noon.\n"), domain.FileStat{})
		return noteWriteOut{Path: in.Path}, err
	})
	if err != nil {
		t.Fatal(err)
	}
	handler, err := servertest.NewHandler(map[string]string{"NUMEN_PLUGIN_TOKEN": pluginToken}, func(s *server.Server) error {
		registry.Mount(s)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	plugin := httptest.NewServer(handler)
	t.Cleanup(plugin.Close)
	return numenv1connect.NewPluginToolServiceClient(plugin.Client(), plugin.URL)
}

func callNoteWrite(t *testing.T, client numenv1connect.PluginToolServiceClient, callContext map[string]string) {
	t.Helper()
	req := connect.NewRequest(&v1.CallToolRequest{Name: "note_write", Arguments: []byte(`{"path":"Heat.md"}`), Context: callContext})
	req.Header().Set("Authorization", "Bearer "+pluginToken)
	res, err := client.CallTool(t.Context(), req)
	if err != nil {
		t.Fatal(err)
	}
	if res.Msg.GetError() != 0 || res.Msg.GetResult().GetIsError() {
		t.Fatalf("the tool answered %v", res.Msg)
	}
}

func TestAWriteMadeForAToolCallSendsTheRunOfTheCall(t *testing.T) {
	h := &runHeaderHost{}
	core := httptest.NewServer(handler(h))
	t.Cleanup(core.Close)
	client := newToolClient(t, host.NewHost(hostcall.Endpoint{BaseURL: core.URL, Token: "tok"}))

	callNoteWrite(t, client, map[string]string{"app/run": "01JRUNHEAT0000000000000000", "org.example.sample/item": "k7"})

	if len(h.runs) != 1 || h.runs[0] != "01JRUNHEAT0000000000000000" {
		t.Errorf("the host received the runs %q, want the run of the tool call", h.runs)
	}
}

func TestAWriteMadeForAToolCallWithoutARunSendsNone(t *testing.T) {
	h := &runHeaderHost{}
	core := httptest.NewServer(handler(h))
	t.Cleanup(core.Close)
	client := newToolClient(t, host.NewHost(hostcall.Endpoint{BaseURL: core.URL, Token: "tok"}))

	callNoteWrite(t, client, map[string]string{"org.example.sample/item": "k7"})

	if len(h.runs) != 1 || h.runs[0] != "" {
		t.Errorf("the host received the runs %q, want one write with no run", h.runs)
	}
}

func TestAWriteOutsideAToolCallSendsNoRun(t *testing.T) {
	h := &runHeaderHost{}
	core := httptest.NewServer(handler(h))
	t.Cleanup(core.Close)

	_, err := host.NewHost(hostcall.Endpoint{BaseURL: core.URL, Token: "tok"}).Files.Write(t.Context(), "Heat.md", []byte("# Heat\n"), domain.FileStat{})

	if err != nil || len(h.runs) != 1 || h.runs[0] != "" {
		t.Errorf("the host received the runs %q (%v), want one write with no run", h.runs, err)
	}
}
