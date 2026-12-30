package core_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/proto"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/contracts/acp"
	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
	"github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1/numenv1connect"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/domain/embedding"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/fakecompute"
)

func (p *phone) getPermission(t *testing.T) string {
	t.Helper()
	return asString(t, p.ask(t, "/"+p.core.GetServiceName("compute")+"/GetPermission", map[string]any{})["state"])
}

func (p *phone) setPermission(t *testing.T, state string) {
	t.Helper()
	p.ask(t, "/"+p.core.GetServiceName("compute")+"/SetPermission", map[string]any{"state": state})
}

func (s computeStandIn) listContentPaths() []string {
	var paths []string
	for _, one := range s.compute.ListBearers() {
		if one.Path != fakecompute.ModelsPath && one.Path != fakecompute.UsagePath {
			paths = append(paths, one.Path)
		}
	}
	return paths
}

func openAgentTask(
	ctx context.Context, t *testing.T, vaultID string, client numenv1connect.ConnectionCallServiceClient, prompt string,
) *connect.ServerStreamForClient[v1.ConnectionCallServiceCallResponse] {
	t.Helper()
	rows, err := client.ListRows(ctx, connect.NewRequest(&v1.ConnectionCallServiceListRowsRequest{PluginId: "app", Operation: acp.OperationTask}))
	if err != nil || len(rows.Msg.GetRows()) != 1 {
		t.Fatalf("the rows of acp.task are %v, %v, want the one of the agent", rows, err)
	}
	row := rows.Msg.GetRows()[0]
	payload, err := proto.Marshal(&acp.TaskRequest{Prompt: prompt, Conversation: prompt, VaultId: vaultID})
	if err != nil {
		t.Fatal(err)
	}
	stream, err := client.Call(ctx, connect.NewRequest(&v1.ConnectionCallServiceCallRequest{
		PluginId: "app", Operation: acp.OperationTask, Payload: payload, Priority: v1.Priority_PRIORITY_INTERACTIVE,
		PreferredRow: &v1.PreferredRow{
			ConnectionId: row.GetConnectionId(), Options: map[string]string{"model": listAgentModels(ctx, t, client, row)[0].GetValue()},
		},
	}))
	if err != nil {
		t.Fatal(err)
	}
	return stream
}

func expectFailedCall(t *testing.T, what string, stream *connect.ServerStreamForClient[v1.ConnectionCallServiceCallResponse]) {
	t.Helper()
	for receiveFrame(stream) {
		if stream.Msg().GetFailure() != nil {
			return
		}
	}
	t.Errorf("%s ended with %v, want a failure", what, stream.Err())
}

func expectFailedTranscription(ctx context.Context, t *testing.T, p *phone, vaultID, path string) {
	t.Helper()
	client, address := newPhoneClient(p)
	runTranscribe(ctx, t, numenv1connect.NewCommandServiceClient(client, address, connect.WithProtoJSON()), path)
	window := numenv1connect.NewWindowServiceClient(client, address, connect.WithProtoJSON())
	watchCtx, stopWatch := context.WithCancel(ctx)
	defer stopWatch()
	stream, err := window.WatchTasks(watchCtx, connect.NewRequest(&v1.WatchTasksRequest{
		WindowId: "editor", TextSubject: &v1.TextTaskSubject{VaultId: vaultID, Path: path, Kind: "transcript"},
	}))
	if err != nil {
		t.Fatal(err)
	}
	for stream.Receive() {
		if slices.ContainsFunc(stream.Msg().GetTasks(), func(task *v1.Task) bool { return task.GetFailureReason() != "" }) {
			return
		}
	}
	t.Errorf("the transcription did not fail: %v", stream.Err())
}

// Without the permission nothing the person writes or says reaches Numen Compute, whichever way it takes: a chat with
// the agent, a dictation, the transcription of a recording, a note and a query of semantic search. Once the person
// allows it, the next saved note takes the notes that waited with it, and the agent answers; switched off again, everything stops.
func TestContentIsNotSentWithoutPermission(t *testing.T) {
	stand := startComputeStandIn(t)
	stand.compute.SetModel(embedding.GetComputeModel().Name, embedding.GetComputeModel().Dimensions)
	p, client := startUndecidedPhoneOnCompute(t, stand)
	clients := newPhoneClients(p)
	ctx, cancel := context.WithTimeout(t.Context(), 4*time.Minute)
	defer cancel()
	writeRecording(t, p, recordingPath, recordingBytes)
	if err := os.WriteFile(filepath.Join(p.dir, "vault", "Heron.md"), []byte(heronNote), 0o600); err != nil {
		t.Fatal(err)
	}
	turnSemanticSearchOn(ctx, t, clients, findSearchPlugin(ctx, t, clients).GetId(), findComputeRow(ctx, t, clients))
	vaultID := getOpenVaultID(t, p)
	expectNothingSent := func(decision string) {
		t.Helper()
		before := len(stand.listContentPaths())
		expectFailedCall(t, "the chat", openAgentTask(ctx, t, vaultID, client, "Where does the heron nest?"))
		id := openAudio(t, p.core)
		if _, err := p.core.GetAudio().Write(id, []byte{0x10, 0x00}); err != nil {
			t.Fatal(err)
		}
		expectFailedCall(t, "the dictation", openDictation(ctx, t, client, id))
		p.core.GetAudio().Discard(id)
		expectFailedTranscription(ctx, t, p, vaultID, recordingPath)
		waitFor(ctx, t, "the note found by its words", func() bool {
			return slices.Contains(findPaths(ctx, t, clients, "heron", v1.SearchMode_SEARCH_MODE_HYBRID), "Heron.md")
		})
		if sent := stand.listContentPaths()[before:]; len(sent) != 0 {
			t.Errorf("while the permission is %s, Numen Compute got %q, want nothing", decision, sent)
		}
	}
	if state := p.getPermission(t); state != "undecided" {
		t.Fatalf("the permission is %q before a decision", state)
	}
	expectNothingSent("undecided")

	p.setPermission(t, "allowed")
	p.ask(t, numenv1connect.NoteServiceCreateNoteProcedure, map[string]any{"title": "Tide table"})
	waitFor(ctx, t, "the vectors of the note that waited", func() bool {
		return slices.ContainsFunc(stand.compute.ListEmbedRequests(), hasHeronNote)
	})
	runAllowedTask(ctx, t, vaultID, client)

	p.setPermission(t, "off")
	if state := p.getPermission(t); state != "off" {
		t.Fatalf("the permission is %q after the switch, want off", state)
	}
	expectNothingSent("off")
}

func runAllowedTask(ctx context.Context, t *testing.T, vaultID string, client numenv1connect.ConnectionCallServiceClient) {
	t.Helper()
	stream := openAgentTask(ctx, t, vaultID, client, "And when does it nest?")
	for stream.Receive() {
		if failure := stream.Msg().GetFailure(); failure != nil {
			t.Fatalf("the allowed task failed: %v", failure)
		}
	}
	if err := stream.Err(); err != nil {
		t.Fatal(err)
	}
}

func TestSwitchingAIServicesOffEndsTheRunningAnswer(t *testing.T) {
	stand := startComputeStandIn(t)
	var chats atomic.Int32
	asked, ended := make(chan struct{}, 1), make(chan struct{}, 1)
	web := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != fakecompute.ChatPath {
			stand.compute.ServeHTTP(w, r)
			return
		}
		if _, err := io.Copy(io.Discard, r.Body); err != nil {
			t.Error(err)
		}
		chats.Add(1)
		asked <- struct{}{}
		<-r.Context().Done()
		ended <- struct{}{}
	}))
	t.Cleanup(web.Close)
	stand.url = web.URL
	p, client := startPhoneOnCompute(t, stand)
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()
	stream := openAgentTask(ctx, t, getOpenVaultID(t, p), client, "Where does the heron nest?")
	<-asked

	p.setPermission(t, "off")

	<-ended
	expectFailedCall(t, "the answer", stream)
	if count := chats.Load(); count != 1 {
		t.Errorf("Numen Compute got %d chats, want none after the switch", count)
	}
}

func hasHeronNote(request fakecompute.EmbedRequest) bool {
	return slices.ContainsFunc(request.Input, func(text string) bool { return strings.Contains(text, "The heron stands still") })
}
