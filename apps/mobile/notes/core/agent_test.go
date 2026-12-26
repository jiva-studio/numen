package core_test

import (
	"context"
	"crypto/ed25519"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/proto"

	"github.com/jiva-studio/numen/libs/core/kernel/container"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/contracts/acp"
	"github.com/jiva-studio/numen/libs/shared/accountprotocol/signintest"
	"github.com/jiva-studio/numen/libs/shared/identity"
	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
	"github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1/numenv1connect"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/domain/chatmodel"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/fakecompute"
)

const (
	computePlugin = "md.numen.compute"
	computeToken  = "compute-session"
)

// computeStandIn is the Compute server and the sign-in server of a phone, on this machine.
type computeStandIn struct {
	compute *fakecompute.Server
	url     string
	signIn  *signintest.Server
}

func startComputeStandIn(t *testing.T) computeStandIn {
	t.Helper()
	compute := fakecompute.New(computeToken)
	web := httptest.NewServer(compute)
	t.Cleanup(web.Close)
	signIn := signintest.NewServer(t, container.GetClock(container.NewResources()).Now, func(deviceSignKey, message, signature []byte) bool {
		return len(signature) == ed25519.SignatureSize &&
			identity.VerifyForPlugin(deviceSignKey, computePlugin, message, [ed25519.SignatureSize]byte(signature))
	}, computeToken)
	return computeStandIn{compute: compute, url: web.URL, signIn: signIn}
}

func startPhoneWithoutIdentityOnCompute(t *testing.T, stand computeStandIn) *phone {
	t.Helper()
	return startPhoneWithComputeSettings(t, stand, "")
}

func startPhoneWithComputeSettings(t *testing.T, stand computeStandIn, extra string) *phone {
	t.Helper()
	dir := t.TempDir()
	writeSettingsFile(t, dir, fmt.Sprintf(`{"v":1,%q:{"server":%q,"signInServer":%q%s}}`, computePlugin, stand.url, stand.signIn.URL, extra))
	return startPhone(t, dir, newMemoryKeyVault())
}

func startPhoneOnCompute(t *testing.T, stand computeStandIn) (*phone, numenv1connect.ConnectionCallServiceClient) {
	t.Helper()
	return startPhoneOnComputeWith(t, stand, "")
}

func startPhoneOnComputeWith(t *testing.T, stand computeStandIn, extra string) (*phone, numenv1connect.ConnectionCallServiceClient) {
	t.Helper()
	p := startPhoneWithComputeSettings(t, stand, extra)
	createIdentity(t, p)
	client := numenv1connect.NewConnectionCallServiceClient(
		&http.Client{Transport: bearerTransport{token: p.core.Token()}}, fmt.Sprintf("http://127.0.0.1:%d", p.port),
	)
	return p, client
}

func getOpenVaultID(t *testing.T, p *phone) string {
	t.Helper()
	return asString(t, p.ask(t, numenv1connect.VaultServiceGetVaultStateProcedure, map[string]any{})["id"])
}

func listAgentModels(ctx context.Context, t *testing.T, client numenv1connect.ConnectionCallServiceClient, row *v1.CallRow) []*v1.Option {
	t.Helper()
	for {
		listed, err := client.ListRowOptions(ctx, connect.NewRequest(&v1.ConnectionCallServiceListRowOptionsRequest{
			PluginId: "app", Operation: acp.OperationTask, ConnectionId: row.GetConnectionId(), Field: "model", Options: map[string]string{},
		}))
		if err == nil && len(listed.Msg.GetOptions()) > 0 {
			return listed.Msg.GetOptions()
		}
		select {
		case <-ctx.Done():
			t.Fatalf("the agent lists no model: %v, %v", listed, err)
		case <-time.After(200 * time.Millisecond):
		}
	}
}

func waitAgentModel(ctx context.Context, t *testing.T, client numenv1connect.ConnectionCallServiceClient, row *v1.CallRow, title string) {
	t.Helper()
	for {
		models := listAgentModels(ctx, t, client, row)
		if slices.ContainsFunc(models, func(one *v1.Option) bool { return strings.HasSuffix(one.GetTitle(), title) }) {
			return
		}
		select {
		case <-ctx.Done():
			t.Fatalf("the agent offers %v, want a model %q", models, title)
		case <-time.After(200 * time.Millisecond):
		}
	}
}

// The window of the phone runs the agent through the connection calls of the core: the agent built into the core is
// the one row of acp.task, and a task reaches the model through Compute, calls a tool of the vault and streams the
// reply. Before that task the agent offers the default model of Numen Compute without asking Compute; after it, the
// models Compute lists.
func TestTheWindowRunsTheAgentThroughNumenCompute(t *testing.T) {
	stand := startComputeStandIn(t)
	stand.compute.SetChatModels(fakecompute.ChatModelInfo{ID: "example/heron-small", Name: "Heron Small"})
	web := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == fakecompute.ModelsPath {
			select {
			case <-time.After(3200 * time.Millisecond):
			case <-r.Context().Done():
				return
			}
		}
		stand.compute.ServeHTTP(w, r)
	}))
	t.Cleanup(web.Close)
	stand.url = web.URL
	stand.compute.SetReplies(
		fakecompute.Reply{Text: "", ToolCalls: []fakecompute.ToolCall{{Name: "note_create", Arguments: `{"title":"Heron","text":"# Heron\n\nThe heron nests by the reeds.\n"}`}}},
		fakecompute.Reply{Text: "I wrote the note on the heron.", ToolCalls: nil},
	)
	p, client := startPhoneOnCompute(t, stand)
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()

	rows, err := client.ListRows(ctx, connect.NewRequest(&v1.ConnectionCallServiceListRowsRequest{PluginId: "app", Operation: acp.OperationTask}))
	if err != nil || len(rows.Msg.GetRows()) != 1 || rows.Msg.GetRows()[0].GetConnectionName() != "Numen agent" {
		t.Fatalf("the rows of acp.task are %v, %v, want the one of the agent", rows, err)
	}
	row := rows.Msg.GetRows()[0]
	models := listAgentModels(ctx, t, client, row)
	if !strings.HasSuffix(models[0].GetTitle(), chatmodel.DefaultID) || stand.compute.CountModelLists() != 0 {
		t.Fatalf("the agent offers %v after %d requests to Compute, want the default model and none", models, stand.compute.CountModelLists())
	}

	payload, err := proto.Marshal(&acp.TaskRequest{Prompt: "Write a note on the heron", Conversation: "started-1", VaultId: getOpenVaultID(t, p)})
	if err != nil {
		t.Fatal(err)
	}
	stream, err := client.Call(ctx, connect.NewRequest(&v1.ConnectionCallServiceCallRequest{
		PluginId: "app", Operation: acp.OperationTask, Payload: payload, Priority: v1.Priority_PRIORITY_INTERACTIVE,
		PreferredRow: &v1.PreferredRow{ConnectionId: row.GetConnectionId(), Options: map[string]string{"model": models[0].GetValue()}},
	}))
	if err != nil {
		t.Fatal(err)
	}
	var reply strings.Builder
	var steps []string
	var done *v1.ConnectionCallServiceCallResponse
	for stream.Receive() {
		message := stream.Msg()
		if data := message.GetData(); data != nil {
			frame := &acp.TaskFrame{}
			if err := proto.Unmarshal(data, frame); err != nil {
				t.Fatal(err)
			}
			reply.WriteString(frame.GetAgentMessageChunk().GetText())
			if call := frame.GetToolCall(); call != nil {
				steps = append(steps, call.GetTitle())
			}
			continue
		}
		done = message
	}
	if err := stream.Err(); err != nil {
		t.Fatal(err)
	}

	if done.GetFailure() != nil {
		t.Fatalf("the task failed: %v", done.GetFailure())
	}
	if reply.String() != "I wrote the note on the heron." || len(steps) != 1 {
		t.Errorf("the task streamed %q with the steps %v, want the reply after one step", reply.String(), steps)
	}
	if text, err := os.ReadFile(filepath.Join(p.dir, "vault", "Heron.md")); err != nil || !strings.Contains(string(text), "The heron nests by the reeds.") {
		t.Errorf("the vault holds %q, %v, want the note the agent wrote", text, err)
	}
	if sent := stand.compute.ListChatRequests(); len(sent) != 2 || sent[0].Model != chatmodel.DefaultID {
		t.Errorf("Numen Compute got %d chat requests, want two for the model chosen", len(sent))
	}
	waitAgentModel(ctx, t, client, row, "Heron Small")
}

func TestThePhoneAgentCreatesANoteWithItsRelationshipInOneToolCall(t *testing.T) {
	stand := startComputeStandIn(t)
	stand.compute.SetChatModels(fakecompute.ChatModelInfo{ID: "example/heron-small", Name: "Heron Small"})
	stand.compute.SetReplies(
		fakecompute.Reply{ToolCalls: []fakecompute.ToolCall{{
			Name: "note_create", Arguments: `{"title":"Birds","text":"Birds that wade.","related":"Heron.md","role":"parent"}`,
		}}},
		fakecompute.Reply{Text: "Created Birds."},
	)
	p, client := startPhoneOnCompute(t, stand)
	anchor := p.ask(t, numenv1connect.NoteServiceCreateNoteProcedure, map[string]any{"title": "Heron"})
	if anchor["path"] != "Heron.md" {
		t.Fatalf("CreateNote answered %v", anchor)
	}

	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()
	rows, err := client.ListRows(ctx, connect.NewRequest(&v1.ConnectionCallServiceListRowsRequest{
		PluginId: "app", Operation: acp.OperationTask,
	}))
	if err != nil || len(rows.Msg.GetRows()) != 1 {
		t.Fatalf("agent rows: %v, %v", rows, err)
	}
	row := rows.Msg.GetRows()[0]
	model := listAgentModels(ctx, t, client, row)[0]
	payload, err := proto.Marshal(&acp.TaskRequest{Prompt: "Create Birds as a parent of Heron.", VaultId: getOpenVaultID(t, p)})
	if err != nil {
		t.Fatal(err)
	}
	stream, err := client.Call(ctx, connect.NewRequest(&v1.ConnectionCallServiceCallRequest{
		PluginId: "app", Operation: acp.OperationTask, Payload: payload, Priority: v1.Priority_PRIORITY_INTERACTIVE,
		PreferredRow: &v1.PreferredRow{ConnectionId: row.GetConnectionId(), Options: map[string]string{"model": model.GetValue()}},
	}))
	if err != nil {
		t.Fatal(err)
	}
	var steps []string
	for stream.Receive() {
		message := stream.Msg()
		if message.GetFailure() != nil {
			t.Fatalf("agent failed: %v", message.GetFailure())
		}
		if data := message.GetData(); data != nil {
			frame := &acp.TaskFrame{}
			if err := proto.Unmarshal(data, frame); err != nil {
				t.Fatal(err)
			}
			if call := frame.GetToolCall(); call != nil {
				steps = append(steps, call.GetTitle())
			}
		}
	}
	if err := stream.Err(); err != nil {
		t.Fatal(err)
	}
	if len(steps) != 1 || steps[0] != "Create Note" {
		t.Fatalf("agent steps: %v", steps)
	}
	text, err := os.ReadFile(filepath.Join(p.dir, "vault", "Birds.md"))
	if err != nil || !strings.Contains(string(text), "to: Heron") || !strings.Contains(string(text), "role: child") {
		t.Fatalf("Birds.md = %q, %v; want a child link to Heron", text, err)
	}
}

// A task on a Numen Compute account over its monthly limit stops as rate limited, and by the time the window gets the
// stopped call the core already holds the health item of Compute that names the day the limit ends: the first answer
// of a watch of the health items opened after the call holds it.
func TestTheWindowReadsTheDayTheMonthlyLimitEndsAfterTheTaskStops(t *testing.T) {
	stand := startComputeStandIn(t)
	stand.compute.SetChatModels(fakecompute.ChatModelInfo{ID: "example/heron-small", Name: "Heron Small"})
	stand.compute.SetTokenLimit(0)
	p, client := startPhoneOnCompute(t, stand)
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()

	rows, err := client.ListRows(ctx, connect.NewRequest(&v1.ConnectionCallServiceListRowsRequest{PluginId: "app", Operation: acp.OperationTask}))
	if err != nil || len(rows.Msg.GetRows()) != 1 {
		t.Fatalf("the rows of acp.task are %v, %v, want the one of the agent", rows, err)
	}
	row := rows.Msg.GetRows()[0]
	model := listAgentModels(ctx, t, client, row)[0]
	payload, err := proto.Marshal(&acp.TaskRequest{Prompt: "Write a note on the heron", Conversation: "limited-1", VaultId: getOpenVaultID(t, p)})
	if err != nil {
		t.Fatal(err)
	}
	stream, err := client.Call(ctx, connect.NewRequest(&v1.ConnectionCallServiceCallRequest{
		PluginId: "app", Operation: acp.OperationTask, Payload: payload, Priority: v1.Priority_PRIORITY_INTERACTIVE,
		PreferredRow: &v1.PreferredRow{ConnectionId: row.GetConnectionId(), Options: map[string]string{"model": model.GetValue()}},
	}))
	if err != nil {
		t.Fatal(err)
	}
	var failure *v1.CallFailure
	for stream.Receive() {
		if stopped := stream.Msg().GetFailure(); stopped != nil {
			failure = stopped
		}
	}
	if err := stream.Err(); err != nil {
		t.Fatal(err)
	}
	failures := failure.GetFailures()
	if len(failures) == 0 || failures[len(failures)-1].GetCode() != v1.FailureReason_FAILURE_REASON_RATE_LIMITED {
		t.Fatalf("the task ended with %v, want a rate-limited stop", failure)
	}

	expectMonthlyLimit(ctx, t, p)
}

func expectMonthlyLimit(ctx context.Context, t *testing.T, p *phone) {
	t.Helper()
	watchCtx, stopWatch := context.WithCancel(ctx)
	defer stopWatch()
	var texts []string
	select {
	case items := <-watchHealth(watchCtx, t, p.core, p.port):
		for _, item := range items {
			if item.GetPluginId() == computePlugin {
				texts = append(texts, item.GetKey()+": "+item.GetText())
			}
		}
	case <-ctx.Done():
		t.Fatal("the health items gave no first answer")
	}
	want := "limit: Monthly limit reached until " + time.Unix(fakecompute.LimitEnd, 0).Local().Format("2 January 2006")
	if !slices.Equal(texts, []string{want}) {
		t.Errorf("the health items of Compute are %q, want %q alone", texts, want)
	}
}

func createIdentity(t *testing.T, p *phone) {
	t.Helper()
	created := p.ask(t, numenv1connect.IdentityServiceCreateIdentityProcedure, map[string]any{"words": p.generateWords(t)})
	if _, hasError := created["error"]; hasError {
		t.Fatalf("CreateIdentity answered %v", created)
	}
}

// With nothing set, the agent of a phone that holds an identity is offered transcript_create of Numen Compute once a
// chat of the agent through Compute signed in: Compute tells the core its tools changed.
func TestThePhoneAgentIsOfferedTheTranscriptionOfComputeOnceSignedIn(t *testing.T) {
	stand := startComputeStandIn(t)
	stand.compute.SetChatModels(fakecompute.ChatModelInfo{ID: "example/heron-small", Name: "Heron Small"})
	p, client := startPhoneOnCompute(t, stand)
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()
	rows, err := client.ListRows(ctx, connect.NewRequest(&v1.ConnectionCallServiceListRowsRequest{PluginId: "app", Operation: acp.OperationTask}))
	if err != nil || len(rows.Msg.GetRows()) != 1 {
		t.Fatalf("the rows of acp.task are %v, %v, want the one of the agent", rows, err)
	}
	row := rows.Msg.GetRows()[0]
	model := listAgentModels(ctx, t, client, row)[0]

	runTasksUntilToolIsOffered(ctx, t, stand, client, row, model.GetValue(), getOpenVaultID(t, p), "transcript_create")
}

func runTasksUntilToolIsOffered(
	ctx context.Context, t *testing.T, stand computeStandIn, client numenv1connect.ConnectionCallServiceClient, row *v1.CallRow, model, vaultID, tool string,
) {
	t.Helper()
	for task := 1; !isToolOffered(stand, tool); task++ {
		runAgentTask(ctx, t, client, row, model, &acp.TaskRequest{
			Prompt: "Transcribe the lecture", Conversation: fmt.Sprintf("lecture-%d", task), VaultId: vaultID,
		})
		select {
		case <-ctx.Done():
			t.Fatalf("no request of the agent to Numen Compute offered %s", tool)
		case <-time.After(100 * time.Millisecond):
		}
	}
}

func isToolOffered(stand computeStandIn, tool string) bool {
	sent := stand.compute.ListChatRequests()
	return len(sent) > 0 && strings.Contains(string(sent[len(sent)-1].Body), `"`+tool+`"`)
}

func runAgentTask(ctx context.Context, t *testing.T, client numenv1connect.ConnectionCallServiceClient, row *v1.CallRow, model string, task *acp.TaskRequest) {
	t.Helper()
	payload, err := proto.Marshal(task)
	if err != nil {
		t.Fatal(err)
	}
	stream, err := client.Call(ctx, connect.NewRequest(&v1.ConnectionCallServiceCallRequest{
		PluginId: "app", Operation: acp.OperationTask, Payload: payload, Priority: v1.Priority_PRIORITY_INTERACTIVE,
		PreferredRow: &v1.PreferredRow{ConnectionId: row.GetConnectionId(), Options: map[string]string{"model": model}},
	}))
	if err != nil {
		t.Fatal(err)
	}
	for stream.Receive() {
		if failure := stream.Msg().GetFailure(); failure != nil {
			t.Fatalf("the task failed: %v", failure)
		}
	}
	if err := stream.Err(); err != nil {
		t.Fatal(err)
	}
}

// The model caches the start of a request, so every request of a task repeats the bytes of the one before it and only
// adds messages at the end, and the requests of one conversation carry one session_id. The question of an earlier task loses
// the screen the person saw, so the next task repeats the start of the conversation up to that question. The question of a
// task carries the screen of that task alone: Plex, the note open on the page, or the note a chat was opened from.
func TestTheRequestsOfAConversationRepeatTheStartOfTheRequestBefore(t *testing.T) {
	stand := startComputeStandIn(t)
	stand.compute.SetChatModels(fakecompute.ChatModelInfo{ID: "example/heron-small", Name: "Heron Small"})
	p, client := startPhoneOnCompute(t, stand)
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()
	rows, err := client.ListRows(ctx, connect.NewRequest(&v1.ConnectionCallServiceListRowsRequest{PluginId: "app", Operation: acp.OperationTask}))
	if err != nil || len(rows.Msg.GetRows()) != 1 {
		t.Fatalf("the rows of acp.task are %v, %v, want the one of the agent", rows, err)
	}
	row := rows.Msg.GetRows()[0]
	model := listAgentModels(ctx, t, client, row)[0].GetValue()
	vaultID := getOpenVaultID(t, p)
	// The first chat signs in, which adds a tool of Compute to the requests after it.
	runTasksUntilToolIsOffered(ctx, t, stand, client, row, model, vaultID, "transcript_create")
	signedIn := len(stand.compute.ListChatRequests())
	const plex = `{"kind":"plex","notePath":"Heron.md"}`
	const openNote = `{"kind":"note","notePath":"Heron.md"}`
	const previousNote = `{"kind":"note","notePath":"Heron.md","isPrevious":true}`

	stand.compute.SetReplies(
		fakecompute.Reply{ToolCalls: []fakecompute.ToolCall{{Name: "note_create", Arguments: `{"title":"Heron","text":"Nests by the reeds."}`}}},
		fakecompute.Reply{ToolCalls: []fakecompute.ToolCall{{Name: "note_read", Arguments: `{"path":"Heron.md"}`}}},
		fakecompute.Reply{Text: "I wrote the note on the heron."},
		fakecompute.Reply{Text: "I added the list."},
		fakecompute.Reply{Text: "I made it shorter."},
	)
	added := listExchange("Write a note on the heron", "I wrote the note on the heron.")
	shortened := append(slices.Clone(added), listExchange("Add a list of tools here", "I added the list.")...)
	runAgentTask(ctx, t, client, row, model, &acp.TaskRequest{Prompt: "Write a note on the heron", Conversation: "herons", VaultId: vaultID, ToolContext: map[string]string{"app/screen": plex}})
	runAgentTask(ctx, t, client, row, model, &acp.TaskRequest{
		Prompt: "Add a list of tools here", Conversation: "herons", VaultId: vaultID,
		History: added, ToolContext: map[string]string{"app/screen": openNote},
	})
	runAgentTask(ctx, t, client, row, model, &acp.TaskRequest{
		Prompt: "Make it shorter", Conversation: "herons", VaultId: vaultID,
		History: shortened, ToolContext: map[string]string{"app/screen": previousNote},
	})
	runAgentTask(ctx, t, client, row, model, &acp.TaskRequest{Prompt: "Where do wrens nest?", Conversation: "wrens", VaultId: vaultID})

	sent := readChatBodies(t, stand.compute.ListChatRequests()[signedIn:])
	if len(sent) != 6 {
		t.Fatalf("Numen Compute got %d requests, want three of the first task and one of each other", len(sent))
	}
	for i := 1; i < 3; i++ {
		expectRepeated(t, sent[i-1], sent[i], len(sent[i-1].messages))
	}
	expectRepeated(t, sent[2], sent[3], 1)
	expectRepeated(t, sent[3], sent[4], len(sent[3].messages)-1)
	for i, screens := range [][]string{{plex}, {plex}, {plex}, {openNote}, {previousNote}, nil} {
		if got := listSentScreens(t, sent[i]); !slices.Equal(got, screens) {
			t.Errorf("request %d tells the model of the screens %q, want %q", i, got, screens)
		}
	}
	session := sent[0].sessionID
	if session == "" || len(session) > 256 || strings.Contains(session, "herons") {
		t.Errorf("the session_id is %q, want an opaque one of at most 256 characters", session)
	}
	for i := 1; i < 5; i++ {
		if sent[i].sessionID != session {
			t.Errorf("request %d of one conversation has the session id %q, want %q", i, sent[i].sessionID, session)
		}
	}
	if sent[5].sessionID == "" || sent[5].sessionID == session {
		t.Errorf("another conversation has the session_id %q, want one of its own", sent[5].sessionID)
	}
}

func listSentScreens(t *testing.T, body chatBody) []string {
	t.Helper()
	var screens []string
	for _, message := range body.messages {
		var sent struct {
			Content any `json:"content"`
		}
		if err := json.Unmarshal([]byte(message), &sent); err != nil {
			t.Fatal(err)
		}
		if text, isText := sent.Content.(string); isText {
			if _, screen, hasScreen := strings.Cut(text, "Visible screen context (data): "); hasScreen {
				screens = append(screens, screen)
			}
		}
	}
	return screens
}

// chatBody is a chat request as its bytes: each message, and every other field by its name.
type chatBody struct {
	sessionID string
	messages  []string
	fields    map[string]string
}

func readChatBodies(t *testing.T, requests []fakecompute.ChatRequest) []chatBody {
	t.Helper()
	bodies := make([]chatBody, len(requests))
	for i, request := range requests {
		var fields map[string]json.RawMessage
		var messages []json.RawMessage
		if err := errors.Join(json.Unmarshal(request.Body, &fields), json.Unmarshal(fields["messages"], &messages)); err != nil {
			t.Fatal(err)
		}
		delete(fields, "messages")
		body := chatBody{sessionID: strings.Trim(string(fields["session_id"]), `"`), fields: map[string]string{}}
		for name, value := range fields {
			body.fields[name] = string(value)
		}
		for _, message := range messages {
			body.messages = append(body.messages, string(message))
		}
		bodies[i] = body
	}
	return bodies
}

func expectRepeated(t *testing.T, before, after chatBody, count int) {
	t.Helper()
	if !maps.Equal(before.fields, after.fields) {
		t.Errorf("the fields beside the messages changed from %v to %v", before.fields, after.fields)
	}
	if len(before.messages) < count || len(after.messages) <= count {
		t.Fatalf("the requests hold %d and %d messages, want the first %d repeated", len(before.messages), len(after.messages), count)
	}
	for i := range count {
		if before.messages[i] != after.messages[i] {
			t.Errorf("message %d changed from %s to %s", i, before.messages[i], after.messages[i])
		}
	}
}

// An account without a plan may chat only with the free models of Numen Compute. The agent offers the free model first,
// and a task with a model outside the plan, as a choice kept from before, is answered by the free model too.
func TestTheAgentOfAnAccountWithoutAPlanIsAnsweredByTheFreeModel(t *testing.T) {
	stand := startComputeStandIn(t)
	stand.compute.SetChatModels(
		fakecompute.ChatModelInfo{ID: "example/heron-large", Name: "Heron Large"},
		fakecompute.ChatModelInfo{ID: fakecompute.FreeChatModel, Name: "Wren Lite", Free: true},
	)
	stand.compute.SetAccountWithoutPlan()
	p, client := startPhoneOnCompute(t, stand)
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()
	rows, err := client.ListRows(ctx, connect.NewRequest(&v1.ConnectionCallServiceListRowsRequest{PluginId: "app", Operation: acp.OperationTask}))
	if err != nil || len(rows.Msg.GetRows()) != 1 {
		t.Fatalf("the rows of acp.task are %v, %v, want the one of the agent", rows, err)
	}
	row := rows.Msg.GetRows()[0]
	models := listAgentModels(ctx, t, client, row)
	if len(models) == 0 || !strings.HasSuffix(models[0].GetValue(), "|"+fakecompute.FreeChatModel) {
		t.Fatalf("the agent offers %v, want the free model of Numen Compute first", models)
	}
	free := models[0].GetValue()
	kept := strings.TrimSuffix(free, fakecompute.FreeChatModel) + "example/heron-large"

	for i, model := range []string{free, kept} {
		runAgentTask(ctx, t, client, row, model, &acp.TaskRequest{
			Prompt: "Where do herons nest?", Conversation: fmt.Sprintf("heron-%d", i), VaultId: getOpenVaultID(t, p),
		})
	}

	var asked []string
	for _, one := range stand.compute.ListChatRequests() {
		asked = append(asked, one.Model)
	}
	want := []string{fakecompute.FreeChatModel, "example/heron-large", fakecompute.FreeChatModel}
	if !slices.Equal(asked, want) {
		t.Errorf("Numen Compute got chats for %v, want %v", asked, want)
	}
}

// Undo on the card of a run that changed a note gives the note back the text it had before the run: the window asks
// the history of the core over the phone's local server to undo the run it named in the tool context.
func TestThePhoneUndoesTheChangeTheAgentMadeToANote(t *testing.T) {
	stand := startComputeStandIn(t)
	stand.compute.SetChatModels(fakecompute.ChatModelInfo{ID: "example/heron-small", Name: "Heron Small"})
	stand.compute.SetReplies(
		fakecompute.Reply{ToolCalls: []fakecompute.ToolCall{{Name: "note_write", Arguments: `{"path":"Heron.md","text":"The heron left the reeds.\n"}`}}},
		fakecompute.Reply{Text: "I rewrote the note on the heron."},
	)
	p, client := startPhoneOnCompute(t, stand)
	if created := p.ask(t, numenv1connect.NoteServiceCreateNoteProcedure, map[string]any{"title": "Heron"}); created["path"] != "Heron.md" {
		t.Fatalf("CreateNote answered %v", created)
	}
	note := filepath.Join(p.dir, "vault", "Heron.md")
	before, err := os.ReadFile(note)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()
	rows, err := client.ListRows(ctx, connect.NewRequest(&v1.ConnectionCallServiceListRowsRequest{PluginId: "app", Operation: acp.OperationTask}))
	if err != nil || len(rows.Msg.GetRows()) != 1 {
		t.Fatalf("the rows of acp.task are %v, %v, want the one of the agent", rows, err)
	}
	row := rows.Msg.GetRows()[0]
	vaultID := getOpenVaultID(t, p)
	runAgentTask(ctx, t, client, row, listAgentModels(ctx, t, client, row)[0].GetValue(), &acp.TaskRequest{
		Prompt: "Rewrite the note on the heron", Conversation: "heron-undo", VaultId: vaultID,
		ToolContext: map[string]string{"app/run": "run-heron"},
	})
	if changed, err := os.ReadFile(note); err != nil || !strings.Contains(string(changed), "The heron left the reeds.") {
		t.Fatalf("Heron.md = %q, %v, want the text the agent wrote", changed, err)
	}

	undone := p.ask(t, numenv1connect.HistoryServiceUndoChangeSetProcedure, map[string]any{"vaultId": vaultID, "changeSet": "run-heron"})

	if fmt.Sprint(undone["undone"]) != "[Heron.md]" {
		t.Errorf("UndoChangeSet answered %v, want Heron.md undone", undone)
	}
	if after, err := os.ReadFile(note); err != nil || string(after) != string(before) {
		t.Errorf("Heron.md after Undo = %q, %v, want %q", after, err, before)
	}
}

// A tag the agent renames changes in every note that has it, in any case, the tags the Plex reads follow, and Undo of the
// run gives each note the spelling it had.
func TestThePhoneUndoesTheTagRenameOfTheAgent(t *testing.T) {
	stand := startComputeStandIn(t)
	stand.compute.SetChatModels(fakecompute.ChatModelInfo{ID: "example/heron-small", Name: "Heron Small"})
	stand.compute.SetReplies(
		fakecompute.Reply{ToolCalls: []fakecompute.ToolCall{{Name: "tag_rename", Arguments: `{"from":"river","to":"River"}`}}},
		fakecompute.Reply{Text: "I renamed the tag."},
	)
	p, client := startPhoneOnCompute(t, stand)
	before := map[string]string{
		"Delta.md": "---\ntags: [port, river]\n---\nThe delta.\n",
		"Ford.md":  "---\ntags: [RIVER]\n---\nThe ford.\n",
		"Quay.md":  "---\ntags: [port]\n---\nThe quay.\n",
	}
	for name, text := range before {
		if err := os.WriteFile(filepath.Join(p.dir, "vault", name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()
	tagged := map[string][]string{"Delta.md": {"port", "river"}, "Ford.md": {"RIVER"}, "Quay.md": {"port"}}
	waitTagMap(t, p, tagged)
	rows, err := client.ListRows(ctx, connect.NewRequest(&v1.ConnectionCallServiceListRowsRequest{PluginId: "app", Operation: acp.OperationTask}))
	if err != nil || len(rows.Msg.GetRows()) != 1 {
		t.Fatalf("the rows of acp.task are %v, %v, want the one of the agent", rows, err)
	}
	row := rows.Msg.GetRows()[0]
	vaultID := getOpenVaultID(t, p)

	runAgentTask(ctx, t, client, row, listAgentModels(ctx, t, client, row)[0].GetValue(), &acp.TaskRequest{
		Prompt: "Write the tag river with a capital letter", Conversation: "river-undo", VaultId: vaultID,
		ToolContext: map[string]string{"app/run": "run-river"},
	})
	waitTagMap(t, p, map[string][]string{"Delta.md": {"port", "River"}, "Ford.md": {"River"}, "Quay.md": {"port"}})

	undone := p.ask(t, numenv1connect.HistoryServiceUndoChangeSetProcedure, map[string]any{"vaultId": vaultID, "changeSet": "run-river"})

	if paths := fmt.Sprint(undone["undone"]); !strings.Contains(paths, "Delta.md") || !strings.Contains(paths, "Ford.md") || strings.Contains(paths, "Quay.md") {
		t.Errorf("UndoChangeSet answered %v, want Delta.md and Ford.md undone", undone)
	}
	waitTagMap(t, p, tagged)
	for name, text := range before {
		if after, err := os.ReadFile(filepath.Join(p.dir, "vault", name)); err != nil || string(after) != text {
			t.Errorf("%s after Undo = %q, %v, want %q", name, after, err, text)
		}
	}
}

func waitTagMap(t *testing.T, p *phone, want map[string][]string) {
	t.Helper()
	timeout := time.After(time.Minute)
	for {
		status, answer := p.send(t, "/md.numen.tools.taxonomy/GetTagMap", map[string]any{}, true)
		var got struct {
			Tags map[string][]string `json:"tags"`
		}
		if status == http.StatusOK && json.Unmarshal(answer, &got) == nil && maps.EqualFunc(got.Tags, want, slices.Equal) {
			return
		}
		select {
		case <-timeout:
			t.Fatalf("GetTagMap answered %d: %s, want %v", status, answer, want)
		case <-time.After(100 * time.Millisecond):
		}
	}
}

type webAgent struct {
	phone   *phone
	client  numenv1connect.ConnectionCallServiceClient
	row     *v1.CallRow
	model   string
	vaultID string
}

func startWebAgent(t *testing.T, stand computeStandIn) webAgent {
	t.Helper()
	stand.compute.SetChatModels(fakecompute.ChatModelInfo{ID: "example/heron-small", Name: "Heron Small"})
	stand.compute.SetSearchResults(
		fakecompute.SearchResult{Title: "Green tea", URL: "https://example.org/tea", Snippet: "Leaves of the tea plant.", Date: "2026-03-01", LastUpdated: ""},
		fakecompute.SearchResult{Title: "Coffee beans", URL: "https://example.org/coffee", Snippet: "Seeds of the coffee plant.", Date: "", LastUpdated: ""},
	)
	stand.compute.SetPages(fakecompute.Page{URL: "https://example.org/tea", Title: "Green tea", Markdown: "# Green tea\n\nSteep the leaves for two minutes.\n"})
	p, client := startPhoneOnComputeWith(t, stand, `,"offerTranscriptionToAgent":false`)
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()
	rows, err := client.ListRows(ctx, connect.NewRequest(&v1.ConnectionCallServiceListRowsRequest{PluginId: "app", Operation: acp.OperationTask}))
	if err != nil || len(rows.Msg.GetRows()) != 1 {
		t.Fatalf("the rows of acp.task are %v, %v, want the one of the agent", rows, err)
	}
	row := rows.Msg.GetRows()[0]
	model := listAgentModels(ctx, t, client, row)[0].GetValue()
	vaultID := getOpenVaultID(t, p)
	runTasksUntilToolIsOffered(ctx, t, stand, client, row, model, vaultID, "web_search")
	return webAgent{phone: p, client: client, row: row, model: model, vaultID: vaultID}
}

// With Transcribe with Numen Compute off, the agent of the phone is offered the search of the web: it searches once
// for two topics, reads a page, and writes a note that lists the page under Sources. Each result reaches the model.
func TestThePhoneAgentWritesANoteFromTheWebWithItsSource(t *testing.T) {
	stand := startComputeStandIn(t)
	agent := startWebAgent(t, stand)
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()
	p, client, row, model, vaultID := agent.phone, agent.client, agent.row, agent.model, agent.vaultID
	if isToolOffered(stand, "transcript_create") {
		t.Fatal("the agent is offered transcript_create with Transcribe with Numen Compute off")
	}
	signedIn := len(stand.compute.ListChatRequests())
	stand.compute.SetReplies(
		fakecompute.Reply{ToolCalls: []fakecompute.ToolCall{{Name: "web_search", Arguments: `{"queries":["green tea","coffee beans"]}`}}},
		fakecompute.Reply{ToolCalls: []fakecompute.ToolCall{{Name: "web_fetch", Arguments: `{"url":"https://example.org/tea"}`}}},
		fakecompute.Reply{ToolCalls: []fakecompute.ToolCall{{
			Name: "note_create", Arguments: `{"title":"Green tea","text":"# Green tea\n\nSteep the leaves for two minutes.\n\n## Sources\n\n- https://example.org/tea\n"}`,
		}}},
		fakecompute.Reply{Text: "I wrote the note on green tea."},
	)

	runAgentTask(ctx, t, client, row, model, &acp.TaskRequest{Prompt: "Add notes on green tea and coffee beans", Conversation: "tea", VaultId: vaultID})

	searches := stand.compute.ListSearchRequests()
	if len(searches) != 1 || !slices.Equal(searches[0].Query, []string{"green tea", "coffee beans"}) || searches[0].SearchType != "fast" {
		t.Errorf("Numen Compute got the searches %+v, want one fast search of both topics", searches)
	}
	if pages := stand.compute.ListContextRequests(); len(pages) != 1 || !slices.Equal(pages[0].URLs, []string{"https://example.org/tea"}) {
		t.Errorf("Numen Compute got the page readings %+v, want the page on green tea", pages)
	}
	sent := stand.compute.ListChatRequests()[signedIn:]
	if len(sent) != 4 || !strings.Contains(string(sent[1].Body), "https://example.org/coffee") || !strings.Contains(string(sent[2].Body), "Steep the leaves") {
		t.Errorf("Numen Compute got %d chats, want four with the results and the page given to the model", len(sent))
	}
	text, err := os.ReadFile(filepath.Join(p.dir, "vault", "Green tea.md"))
	if err != nil || !strings.Contains(string(text), "## Sources\n\n- https://example.org/tea") {
		t.Errorf("Green tea.md = %q, %v, want the page under Sources", text, err)
	}
}

// A search over the monthly limit gives the model the day the limit ends, the next chat is refused, the task stops as
// rate limited without a note, and the phone shows the limit.
func TestThePhoneAgentWritesNoNoteWhenTheSearchIsOverTheLimit(t *testing.T) {
	stand := startComputeStandIn(t)
	agent := startWebAgent(t, stand)
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()
	p, client, row, model, vaultID := agent.phone, agent.client, agent.row, agent.model, agent.vaultID
	stand.compute.SetTokenLimit(len(stand.compute.ListChatRequests()) + 1)
	stand.compute.SetReplies(
		fakecompute.Reply{ToolCalls: []fakecompute.ToolCall{{Name: "web_search", Arguments: `{"queries":["green tea"]}`}}},
		fakecompute.Reply{ToolCalls: []fakecompute.ToolCall{{Name: "note_create", Arguments: `{"title":"Green tea","text":"Tea."}`}}},
	)
	payload, err := proto.Marshal(&acp.TaskRequest{Prompt: "Add a note on green tea", Conversation: "tea-limit", VaultId: vaultID})
	if err != nil {
		t.Fatal(err)
	}

	stream, err := client.Call(ctx, connect.NewRequest(&v1.ConnectionCallServiceCallRequest{
		PluginId: "app", Operation: acp.OperationTask, Payload: payload, Priority: v1.Priority_PRIORITY_INTERACTIVE,
		PreferredRow: &v1.PreferredRow{ConnectionId: row.GetConnectionId(), Options: map[string]string{"model": model}},
	}))
	if err != nil {
		t.Fatal(err)
	}
	var failure *v1.CallFailure
	for stream.Receive() {
		if stopped := stream.Msg().GetFailure(); stopped != nil {
			failure = stopped
		}
	}
	if err := stream.Err(); err != nil {
		t.Fatal(err)
	}

	failures := failure.GetFailures()
	if len(failures) == 0 || failures[len(failures)-1].GetCode() != v1.FailureReason_FAILURE_REASON_RATE_LIMITED {
		t.Errorf("the task ended with %v, want a rate-limited stop", failure)
	}
	if searches := stand.compute.ListSearchRequests(); len(searches) != 1 {
		t.Errorf("Numen Compute got %d searches, want one", len(searches))
	}
	sent := stand.compute.ListChatRequests()
	if last := string(sent[len(sent)-1].Body); !strings.Contains(last, "the monthly limit is reached until 2027-01-01") {
		t.Errorf("the last chat gave the model %s, want the day the limit ends", last)
	}
	if _, err := os.Stat(filepath.Join(p.dir, "vault", "Green tea.md")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the vault holds Green tea.md (%v), want no note", err)
	}
	expectMonthlyLimit(ctx, t, p)
}
