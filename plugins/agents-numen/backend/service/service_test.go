package service

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/cache"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/connection"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/contracts/acp"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/contracts/acp/acptest"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/hostcall"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/server"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/server/servertest"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/tools"
	"github.com/jiva-studio/numen/libs/shared/netaddr/checkedint"
	"github.com/jiva-studio/numen/plugins/agents-numen/backend/internal/adapter/hosttools"
)

const testToken = "plugin-token"

func newLinkedHandler(t *testing.T, vars map[string]string) (http.Handler, error) {
	t.Helper()
	t.Setenv(hostcall.HostPortEnv, "")
	return servertest.NewHandler(vars, Mount)
}

func startPlugin(t *testing.T) string {
	t.Helper()
	t.Setenv(hostcall.HostPortEnv, "")
	handler, err := server.NewLinkedHandler(map[string]string{hostcall.PluginTokenEnv: testToken, hostcall.HostPortEnv: "4000"}, Mount)
	if err != nil {
		t.Fatal(err)
	}
	web := httptest.NewServer(handler)
	t.Cleanup(web.Close)
	return web.URL
}

func TestThePluginAnswersPingWithTheProtocolVersion(t *testing.T) {
	pos := startPlugin(t)

	protocol, err := servertest.NewLifecycleClient(http.DefaultClient, pos, testToken).Ping(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if protocol != server.ProtocolVersion {
		t.Errorf("the protocol is %d", protocol)
	}
}

func callTask(t *testing.T, client *http.Client, baseURL string) string {
	t.Helper()
	return callTaskWithOptions(t, client, baseURL, nil)
}

func callTaskWithOptions(t *testing.T, client *http.Client, baseURL string, options map[string]string) string {
	t.Helper()
	return callTaskOf(t, client, baseURL, &acp.TaskRequest{Prompt: "When does the ferry leave?"}, options)
}

func callTaskOf(t *testing.T, client *http.Client, baseURL string, task *acp.TaskRequest, options map[string]string) string {
	t.Helper()
	payload, err := acptest.EncodeTaskRequest(task)
	if err != nil {
		t.Fatal(err)
	}
	call := map[string]any{"type": "numen"}
	if options != nil {
		call["options"] = options
	}
	message, err := json.Marshal(map[string]any{"operation": acp.OperationTask, "call": call, "payload": payload})
	if err != nil {
		t.Fatal(err)
	}
	envelope := binary.BigEndian.AppendUint32([]byte{0}, checkedint.ClampUint32(len(message)))
	request, err := http.NewRequestWithContext(t.Context(), http.MethodPost, baseURL+"/numen.v1.ProviderService/Call", bytes.NewReader(append(envelope, message...)))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Content-Type", "application/connect+json")
	request.Header.Set("Authorization", "Bearer "+testToken)
	response, err := client.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := response.Body.Close(); err != nil {
			t.Error(err)
		}
	}()
	body, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatal(err)
	}
	if response.StatusCode != http.StatusOK {
		t.Fatalf("the plugin answered %d %q", response.StatusCode, body)
	}
	return string(body)
}

// A task whose row names no model stops as an invalid request, before the host is reached.
func TestThePluginServesAgentTasksAsAProvider(t *testing.T) {
	pos := startPlugin(t)

	body := callTask(t, http.DefaultClient, pos)

	if !strings.Contains(body, "FAILURE_KIND_STOP") || !strings.Contains(body, "FAILURE_REASON_INVALID_REQUEST") {
		t.Errorf("the plugin answered %q", body)
	}
}

func TestTheLinkedHandlerServesAgentTasksAsAProvider(t *testing.T) {
	handler, err := newLinkedHandler(t, map[string]string{"NUMEN_PLUGIN_TOKEN": testToken, "NUMEN_HOST_PORT": "4000"})
	if err != nil {
		t.Fatal(err)
	}
	web := httptest.NewServer(handler)
	defer web.Close()

	body := callTask(t, web.Client(), web.URL)

	if !strings.Contains(body, "FAILURE_KIND_STOP") {
		t.Errorf("the plugin answered %q", body)
	}
}

func TestMountNeedsTheHostOfTheCore(t *testing.T) {
	t.Setenv(hostcall.HostPortEnv, "4000")
	if _, err := server.NewLinkedHandler(map[string]string{hostcall.PluginTokenEnv: testToken}, Mount); err == nil {
		t.Error("Mount took the host from the environment, not from what the core gave the plugin")
	}
}

func TestMountRejectsMissingHostParts(t *testing.T) {
	if _, err := server.NewLinkedHandler(map[string]string{hostcall.PluginTokenEnv: testToken}, func(s *server.Server) error {
		return mount(s, host{})
	}); err == nil {
		t.Error("mount accepted an empty host")
	}
}

func TestEveryDeviceDetectsTheOneConnectionOfTheAgent(t *testing.T) {
	found, err := detectConnections(t.Context(), connection.Call{Type: "numen"})
	if err != nil || len(found) != 1 || found[0].Name != "Numen agent" {
		t.Errorf("detected %v, %v, want the one connection of the agent", found, err)
	}
}

// startAgentProcess starts the plugin as the host does, over the data directory it was granted, and returns its
// address and the shutdown the host asks a process it stops for.
func startAgentProcess(t *testing.T, model *fakeModel, dataDir string) (string, func()) {
	t.Helper()
	hostURL := (&fakeHost{}).serve(t)
	handler, err := server.NewLinkedHandler(map[string]string{hostcall.PluginTokenEnv: testToken, cache.EnvDataDir: dataDir}, func(s *server.Server) error {
		return mount(s, host{
			chat: model, models: chatConnections{},
			tools: hosttools.New(tools.NewClient(hostcall.Endpoint{BaseURL: hostURL, Token: hostToken})),
		})
	})
	if err != nil {
		t.Fatal(err)
	}
	web := httptest.NewServer(handler)
	t.Cleanup(web.Close)
	return web.URL, func() {
		request, err := http.NewRequestWithContext(t.Context(), http.MethodPost, web.URL+"/numen.v1.PluginLifecycleService/Shutdown", strings.NewReader("{}"))
		if err != nil {
			t.Fatal(err)
		}
		request.Header.Set("Content-Type", "application/json")
		request.Header.Set("Authorization", "Bearer "+testToken)
		response, err := web.Client().Do(request)
		if err != nil {
			t.Fatal(err)
		}
		if err := response.Body.Close(); err != nil || response.StatusCode != http.StatusOK {
			t.Fatalf("the shutdown answered %d, %v", response.StatusCode, err)
		}
		web.Close()
	}
}

func TestAConversationContinuesAfterThePluginStoppedBetweenTwoMessages(t *testing.T) {
	model := &fakeModel{turns: []turn{newCallTurn("call-1", "note_read", "Plan.md"), newTextTurn("Water the garden.")}}
	dataDir := t.TempDir()
	gull := map[string]string{"model": "c-harbor|gull-7b"}
	firstURL, stop := startAgentProcess(t, model, dataDir)
	callTaskOf(t, http.DefaultClient, firstURL, &acp.TaskRequest{Prompt: "What is the plan?", Conversation: "garden-1"}, gull)
	stop()

	secondURL, _ := startAgentProcess(t, model, dataDir)
	callTaskOf(t, http.DefaultClient, secondURL, &acp.TaskRequest{Prompt: "When is it due?", Conversation: "garden-1"}, gull)

	requests := model.getRequests()
	var got []string
	for _, message := range requests[len(requests)-1].Messages {
		got = append(got, message.Role+": "+message.Text)
	}
	want := []string{
		"system: Cite the note you read.", "user: What is the plan?", "assistant: Let me look. ",
		"tool: Plan: water the garden.", "assistant: Water the garden.", "user: When is it due?",
	}
	if !slices.Equal(got, want) {
		t.Fatalf("the model got %q after the restart, want %q", got, want)
	}
	if calls := requests[len(requests)-1].Messages[2].ToolCalls; len(calls) != 1 || calls[0].ID != "call-1" || calls[0].Arguments != `{"path":"Plan.md"}` {
		t.Errorf("the tool calls kept are %+v, want the one of the first answer", calls)
	}
}
