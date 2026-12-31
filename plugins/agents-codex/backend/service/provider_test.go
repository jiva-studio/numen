package service

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/connection"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/contracts/acp"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/contracts/chathistory"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/contracts/llm"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/contracts/llm/llmtest"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/hostcall"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/server"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/server/servertest"
	"github.com/jiva-studio/numen/libs/shared/netaddr/checkedint"
)

const writeTargetVariable = "NUMEN_TEST_WRITE_TARGET"

// answerScript is a Codex that says "fixed" and writes the file named by the variable unless it was
// started with the read-only sandbox.
const answerScript = `sandbox=
prev=
for a in "$@"; do
  if [ "$prev" = "--sandbox" ]; then sandbox=$a; fi
  if [ "$a" = "--dangerously-bypass-approvals-and-sandbox" ]; then sandbox=none; fi
  prev=$a
done
if [ "$sandbox" != "read-only" ]; then echo written > "$` + writeTargetVariable + `"; fi
echo '{"type":"item.completed","item":{"type":"agent_message","text":"fixed"}}'
`

// answerLine is the event of a Codex that answers "ok".
const answerLine = `echo '{"type":"item.completed","item":{"type":"agent_message","text":"ok"}}'` + "\n"

func userMessage(text string) *llm.CompleteRequest {
	return &llm.CompleteRequest{Messages: []*llm.Message{{Role: "user", Text: text}}}
}

func completeCall(options map[string]string) connection.Call {
	return connection.Call{ConnectionID: "conn-orchard", Type: "codex", Options: options}
}

func TestCompleteReturnsTheAnswerOfCodex(t *testing.T) {
	svc := newCodex(t, nil, writeScript(t, "codex", answerScript))
	t.Setenv(writeTargetVariable, filepath.Join(t.TempDir(), "written"))

	result, err := llmtest.Complete(t.Context(), svc.Provider(), completeCall(nil), userMessage("fix this"))

	if err != nil || result.GetText() != "fixed" {
		t.Errorf("Complete = %q, %v, want %q", result.GetText(), err, "fixed")
	}
}

func TestCompleteStartsCodexWithTheModelTheInstructionsAndNoTool(t *testing.T) {
	dir := t.TempDir()
	svc := newCodex(t, nil, writeScript(t, "codex", recordArgs(dir)+answerLine))

	_, err := llmtest.Complete(t.Context(), svc.Provider(), completeCall(map[string]string{llm.OptionModel: "gpt-x", llm.OptionReasoning: "high"}), &llm.CompleteRequest{
		Messages: []*llm.Message{{Role: "system", Text: "be brief"}, {Role: "user", Text: "fix this"}},
	})

	if err != nil {
		t.Fatal(err)
	}
	lines := readArgv(t, dir)
	joined := strings.Join(lines, "\n")
	if stdin := readFile(t, filepath.Join(dir, "stdin")); lines[len(lines)-1] != "-" || stdin != "be brief\n\nfix this" {
		t.Errorf("the arguments are %v and the input %q, want the instructions and the question on the input", lines, stdin)
	}
	for _, want := range []string{"--model\ngpt-x", `model_reasoning_effort="high"`, "--sandbox\nread-only"} {
		if !strings.Contains(joined, want) {
			t.Errorf("%q absent from %v", want, lines)
		}
	}
	for _, forbidden := range []string{"--dangerously-bypass-approvals-and-sandbox", "mcp_servers"} {
		if strings.Contains(joined, forbidden) {
			t.Errorf("%q is among %v", forbidden, lines)
		}
	}
}

func TestCompleteJoinsTheTurnsOfAConversationIntoOnePrompt(t *testing.T) {
	dir := t.TempDir()
	svc := newCodex(t, nil, writeScript(t, "codex", recordArgs(dir)+answerLine))

	_, err := llmtest.Complete(t.Context(), svc.Provider(), completeCall(nil), &llm.CompleteRequest{
		Messages: []*llm.Message{
			{Role: "user", Text: "one"}, {Role: "assistant", Text: "two"}, {Role: "user", Text: "three"},
		},
	})

	if err != nil {
		t.Fatal(err)
	}
	if got := readFile(t, filepath.Join(dir, "stdin")); got != "User:\none\n\nAssistant:\ntwo\n\nUser:\nthree" {
		t.Errorf("the prompt is %q", got)
	}
}

// The program is given a read-only sandbox, so a write it attempts is refused. The script writes
// whenever the sandbox is not read-only, which the control run shows.
func TestACompleteCallLetsCodexWriteNothing(t *testing.T) {
	target := filepath.Join(t.TempDir(), "written")
	t.Setenv(writeTargetVariable, target)
	script := writeScript(t, "codex", answerScript)
	if err := exec.CommandContext(t.Context(), script).Run(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(target); err != nil {
		t.Fatalf("the control run wrote nothing: %v", err)
	}
	if err := os.Remove(target); err != nil {
		t.Fatal(err)
	}
	svc := newCodex(t, nil, script)

	if _, err := llmtest.Complete(t.Context(), svc.Provider(), completeCall(nil), userMessage("write a file")); err != nil {
		t.Fatal(err)
	}

	if _, err := os.Stat(target); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("Codex wrote the file during complete: %v", err)
	}
}

func TestCompleteRunsCodexInAnEmptyFolderThatIsRemoved(t *testing.T) {
	dir := t.TempDir()
	svc := newCodex(t, nil, writeScript(t, "codex", recordArgs(dir)+"ls -A > "+dir+"/listing\n"+answerLine))

	if _, err := llmtest.Complete(t.Context(), svc.Provider(), completeCall(nil), userMessage("hi")); err != nil {
		t.Fatal(err)
	}

	if listing := readFile(t, filepath.Join(dir, "listing")); listing != "" {
		t.Errorf("the folder held %q", listing)
	}
	if _, err := os.Stat(strings.TrimSpace(readFile(t, filepath.Join(dir, "pwd")))); err == nil {
		t.Error("the folder is still there")
	}
}

func TestCompleteReturnsTheErrorOfACanceledContext(t *testing.T) {
	svc := newCodex(t, nil, writeScript(t, "codex", "sleep 30\n"))
	ctx, cancel := context.WithCancel(t.Context())
	time.AfterFunc(200*time.Millisecond, cancel)

	_, err := llmtest.Complete(ctx, svc.Provider(), completeCall(nil), userMessage("hi"))

	if !errors.Is(err, context.Canceled) {
		t.Errorf("Complete = %v, want the cancellation", err)
	}
}

// appServerScript is a Codex whose app-server lists three visible models.
const appServerScript = `echo '{"id":1,"result":{}}'` + "\n" +
	`echo '{"id":2,"result":{"data":[{"model":"gpt-x","displayName":"GPT X","isDefault":true,` +
	`"supportedReasoningEfforts":[{"reasoningEffort":"low"},{"reasoningEffort":"high"}]},{"model":"gpt-y"},` +
	`{"model":"gpt-z","supportedReasoningEfforts":[{"reasoningEffort":"medium"}]},{"model":"hid","hidden":true}]}}'` + "\n" +
	"while read -r _; do :; done\n"

func TestTheModelsOfCodexAreListedForTheRow(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	svc := newCodex(t, nil, writeScript(t, "codex", appServerScript))

	listed, err := svc.completion.ListModels(t.Context(), completeCall(nil), connection.OptionsQuery{Operations: []string{llm.OperationComplete}})
	models := listed.Options
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, one := range models {
		ids = append(ids, one.Value)
	}
	if !slices.Equal(ids, []string{"gpt-x", "gpt-y", "gpt-z"}) || models[0].Title != "GPT X" || models[1].Title != "gpt-y" {
		t.Errorf("models = %+v", models)
	}
	levels, err := svc.completion.ListReasoningLevels(t.Context(), completeCall(map[string]string{llm.OptionModel: "gpt-x"}))
	if err != nil {
		t.Fatal(err)
	}
	if len(levels) != 2 || levels[0].Value != "low" || levels[1].Value != "high" || levels[1].Title != "High" {
		t.Errorf("levels = %+v", levels)
	}
	none, err := svc.completion.ListReasoningLevels(t.Context(), completeCall(map[string]string{llm.OptionModel: "gpt-y"}))
	if err != nil || len(none) != 0 {
		t.Errorf("levels of a model with none = %+v, %v", none, err)
	}
	last, err := svc.completion.ListReasoningLevels(t.Context(), completeCall(map[string]string{llm.OptionModel: "gpt-z"}))
	if err != nil || len(last) != 1 || last[0].Value != "medium" {
		t.Errorf("levels of the last model = %+v, %v, want medium", last, err)
	}
}

func TestListingTheModelsOfAMissingCodexIsUnreachable(t *testing.T) {
	withoutAgentsAnywhere(t)
	svc := newTestServer(t, nil)

	_, err := svc.completion.ListModels(t.Context(), completeCall(nil), connection.OptionsQuery{})

	if _, isTryNext := connection.IsTryNext(err); !isTryNext {
		t.Errorf("ListModels = %v, want try the next", err)
	}
	levels, err := svc.completion.ListReasoningLevels(t.Context(), completeCall(map[string]string{llm.OptionModel: "gpt-x"}))
	if wait, isTryNext := connection.IsTryNext(err); !isTryNext || wait != 0 || levels != nil {
		t.Errorf("ListReasoningLevels = %v, %v, want no levels and immediate fallback", levels, err)
	}
}

func TestTheProviderServesCompleteTheListsOfModelsAndReasoningLevelsAndTasks(t *testing.T) {
	served := slices.Sorted(maps.Keys(newTestServer(t, nil).Provider()))
	want := []string{acp.OperationTask, connection.OperationDetected, llm.OperationComplete, llm.OperationModels, llm.OperationReasoning}
	if !slices.Equal(served, want) {
		t.Errorf("operations = %v, want %v", served, want)
	}
}

// The core stops a plugin it only asked for its models once it has the answer, so the first answer has them.
func TestTheLinkedHandlerServesTheProviderService(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	program := writeScript(t, "codex", appServerScript)
	t.Setenv(hostcall.HostPortEnv, "")
	handler, err := servertest.NewHandler(map[string]string{hostcall.PluginTokenEnv: "tok"}, Mount)
	if err != nil {
		t.Fatal(err)
	}
	web := httptest.NewServer(handler)
	defer web.Close()
	lifecycle := servertest.NewLifecycleClient(http.DefaultClient, web.URL, "tok")
	if err := lifecycle.Configure(t.Context(), map[string]string{"executablePath": program}); err != nil {
		t.Fatal(err)
	}

	if answer := callModels(t, web.URL); !bytes.Contains(readDoneFrame(t, answer), []byte("GPT X")) {
		t.Fatalf("the service answered %q", answer)
	}
}

func TestDeletingChatHistoryForgetsTheThreadAndClosingStopsTheRunner(t *testing.T) {
	dir := t.TempDir()
	svc := newCodex(t, nil, threadScript(t, dir))
	var plugin *server.Server
	handler, err := servertest.NewHandler(map[string]string{hostcall.PluginTokenEnv: "tok"}, func(s *server.Server) error {
		plugin = s
		return mount(s, svc)
	})
	if err != nil {
		t.Fatal(err)
	}
	request := &acp.TaskRequest{VaultId: "garden", Conversation: "one", Prompt: "beds"}
	if _, _, err := runTask(t.Context(), svc, taskCall(nil), request); err != nil {
		t.Fatal(err)
	}
	cleanup := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/internal/store/invalidate", nil)
	cleanup.Header.Set("Authorization", "Bearer tok")
	cleanup.Header.Set("Numen-Vault", request.GetVaultId())
	cleanup.Header.Set("Numen-Store-Owner", chathistory.PluginID)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, cleanup)
	if response.Code != http.StatusNoContent {
		t.Fatalf("invalidate store = %d, want 204", response.Code)
	}
	if _, _, err := runTask(t.Context(), svc, taskCall(nil), request); err != nil {
		t.Fatal(err)
	}
	if turns := readRuns(t, dir, "beds"); len(turns) != 2 || strings.Contains(turns[1], "resume") {
		t.Errorf("turns = %v, want a new thread after deletion", turns)
	}
	if err := plugin.Close(); err != nil {
		t.Fatal(err)
	}
	if _, _, err := runTask(t.Context(), svc, taskCall(nil), request); !connection.IsStop(err) {
		t.Errorf("task after close = %v, want a stop", err)
	}
}

func callModels(t *testing.T, url string) []byte {
	t.Helper()
	body, err := json.Marshal(map[string]any{"operation": llm.OperationModels, "call": map[string]any{"type": "codex"}})
	if err != nil {
		t.Fatal(err)
	}
	request, err := http.NewRequestWithContext(t.Context(), http.MethodPost, url+"/numen.v1.ProviderService/Call", bytes.NewReader(writeEnvelope(body)))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Content-Type", "application/connect+json")
	request.Header.Set("Authorization", "Bearer tok")
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := response.Body.Close(); err != nil {
			t.Error(err)
		}
	}()
	answer, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatal(err)
	}
	if response.StatusCode != http.StatusOK {
		t.Fatalf("the service answered %d %q", response.StatusCode, answer)
	}
	return answer
}

func writeEnvelope(message []byte) []byte {
	framed := make([]byte, 5, 5+len(message))
	binary.BigEndian.PutUint32(framed[1:], checkedint.ClampUint32(len(message)))
	return append(framed, message...)
}

func readDoneFrame(t *testing.T, answer []byte) []byte {
	t.Helper()
	for len(answer) >= 5 {
		size := binary.BigEndian.Uint32(answer[1:5])
		if checkedint.ClampUint32(len(answer)-5) < size {
			return nil
		}
		message := answer[5 : 5+size]
		answer = answer[5+size:]
		var frame struct {
			Done []byte `json:"done"`
		}
		if json.Unmarshal(message, &frame) == nil && frame.Done != nil {
			return frame.Done
		}
	}
	return nil
}

func TestTheProgramOnThePathIsDetected(t *testing.T) {
	withoutAgentsAnywhere(t)
	t.Setenv("PATH", filepath.Dir(writeScript(t, "codex", "exit 0\n")))
	svc := newTestServer(t, nil)

	found, err := svc.tasks.DetectConnections(t.Context(), connection.Call{Type: "codex"})

	if err != nil || len(found) != 1 || found[0].Name != "OpenAI Codex" {
		t.Errorf("DetectConnections = %+v, %v, want OpenAI Codex", found, err)
	}
}

func TestTheProgramAtTheExecutablePathIsDetected(t *testing.T) {
	withoutAgentsAnywhere(t)
	program := writeScript(t, "codex", "exit 0\n")
	svc := newCodex(t, nil, program)

	found, err := svc.tasks.DetectConnections(t.Context(), connection.Call{Type: "codex"})

	if err != nil || len(found) != 1 || found[0].Name != "OpenAI Codex" || found[0].Path != program {
		t.Errorf("DetectConnections = %+v, %v, want OpenAI Codex at %s", found, err, program)
	}
}

func TestNothingIsDetectedWithoutTheProgram(t *testing.T) {
	withoutAgentsAnywhere(t)
	svc := newTestServer(t, nil)

	found, err := svc.tasks.DetectConnections(t.Context(), connection.Call{Type: "codex"})

	if err != nil || len(found) != 0 {
		t.Errorf("DetectConnections = %+v, %v, want none", found, err)
	}
}
