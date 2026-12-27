package core_test

import (
	"context"
	"fmt"
	"net/http"
	"testing"
	"time"

	"connectrpc.com/connect"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/contracts/acp"
	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
	"github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1/numenv1connect"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/fakecompute"
)

func waitForMove(
	ctx context.Context, t *testing.T, changes *connect.ServerStreamForClient[v1.WatchVaultChangesResponse],
	notes numenv1connect.NoteServiceClient, from, to string,
) string {
	t.Helper()
	for changes.Receive() {
		for _, move := range changes.Msg().GetMoves() {
			if move.GetFrom() != from || move.GetTo() != to {
				continue
			}
			answer, err := notes.ListRelatedNotes(ctx, connect.NewRequest(&v1.ListRelatedNotesRequest{Paths: []string{to}, Depth: 1}))
			if err != nil || len(answer.Msg.GetGraphs()) != 1 {
				t.Fatalf("ListRelatedNotes of %s: %v, %v", to, answer, err)
			}
			return answer.Msg.GetGraphs()[0].GetFocus().GetTitle()
		}
	}
	t.Fatalf("no change names the move of %s to %s: %v", from, to, changes.Err())
	return ""
}

// A rename by the agent and its undo arrive at the page of the phone as a move with the old and the new path, and by then
// the core answers for the note at its new path. Plex follows its note by that.
func TestWatchVaultChanges_ReportsTheMoveOfAnAgentRenameAndOfItsUndo(t *testing.T) {
	stand := startComputeStandIn(t)
	stand.compute.SetChatModels(fakecompute.ChatModelInfo{ID: "example/heron-small", Name: "Heron Small"})
	stand.compute.SetReplies(
		fakecompute.Reply{ToolCalls: []fakecompute.ToolCall{{Name: "note_rename", Arguments: `{"path":"Heron.md","title":"Egret"}`}}},
		fakecompute.Reply{Text: "I renamed the note."},
	)
	p, client := startPhoneOnCompute(t, stand)
	if created := p.ask(t, numenv1connect.NoteServiceCreateNoteProcedure, map[string]any{"title": "Heron"}); created["path"] != "Heron.md" {
		t.Fatalf("CreateNote answered %v", created)
	}
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()
	web := &http.Client{Transport: bearerTransport{token: p.core.Token()}}
	address := fmt.Sprintf("http://127.0.0.1:%d", p.port)
	notes := numenv1connect.NewNoteServiceClient(web, address)
	changes, err := numenv1connect.NewVaultServiceClient(web, address).WatchVaultChanges(ctx, connect.NewRequest(&v1.WatchVaultChangesRequest{}))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := changes.Close(); err != nil {
			t.Error(err)
		}
	})
	rows, err := client.ListRows(ctx, connect.NewRequest(&v1.ConnectionCallServiceListRowsRequest{PluginId: "app", Operation: acp.OperationTask}))
	if err != nil || len(rows.Msg.GetRows()) != 1 {
		t.Fatalf("the rows of acp.task are %v, %v, want the one of the agent", rows, err)
	}
	row := rows.Msg.GetRows()[0]
	vaultID := getOpenVaultID(t, p)

	runAgentTask(ctx, t, client, row, listAgentModels(ctx, t, client, row)[0].GetValue(), &acp.TaskRequest{
		Prompt: "Rename the note on the heron", Conversation: "heron-rename", VaultId: vaultID,
		ToolContext: map[string]string{"app/run": "run-rename"},
	})
	if title := waitForMove(ctx, t, changes, notes, "Heron.md", "Egret.md"); title != "Egret" {
		t.Errorf("the note at Egret.md is titled %q, want Egret", title)
	}

	p.ask(t, numenv1connect.HistoryServiceUndoChangeSetProcedure, map[string]any{"vaultId": vaultID, "changeSet": "run-rename"})
	waitForMove(ctx, t, changes, notes, "Egret.md", "Heron.md")
}
