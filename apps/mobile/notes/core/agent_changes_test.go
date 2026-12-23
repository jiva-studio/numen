package core_test

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"connectrpc.com/connect"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/contracts/acp"
	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
	"github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1/numenv1connect"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/fakecompute"
)

// The page of the phone lists what a run of the agent changed from the history of the core, because the frames of the run
// name no path for a call on several notes. The history names every note the run wrote, moved or removed, with a note
// whose link followed a rename, and no note of a call that failed.
func TestTheHistoryNamesEveryNoteARunOfTheAgentChanged(t *testing.T) {
	stand := startComputeStandIn(t)
	stand.compute.SetChatModels(fakecompute.ChatModelInfo{ID: "example/heron-small", Name: "Heron Small"})
	stand.compute.SetReplies(
		fakecompute.Reply{ToolCalls: []fakecompute.ToolCall{{Name: "note_create", Arguments: `{"title":"Delta","text":"The delta."}`}}},
		fakecompute.Reply{ToolCalls: []fakecompute.ToolCall{{Name: "note_write", Arguments: `{"path":"Nowhere.md","text":"Nothing."}`}}},
		fakecompute.Reply{ToolCalls: []fakecompute.ToolCall{{Name: "note_rename", Arguments: `{"path":"Quay.md","title":"Pier"}`}}},
		fakecompute.Reply{ToolCalls: []fakecompute.ToolCall{{Name: "note_move", Arguments: `{"paths":["Ford.md","Pier.md"],"folder":"Water"}`}}},
		fakecompute.Reply{ToolCalls: []fakecompute.ToolCall{{Name: "tag_rename", Arguments: `{"from":"river","to":"River"}`}}},
		fakecompute.Reply{ToolCalls: []fakecompute.ToolCall{{Name: "note_remove", Arguments: `{"paths":["Old.md"]}`}}},
		fakecompute.Reply{Text: "I tidied up the notes."},
	)
	p, client := startPhoneOnCompute(t, stand)
	for name, text := range map[string]string{
		"Bay.md":  "---\ntags: [river]\n---\nThe bay by the [[Quay]].\n",
		"Ford.md": "---\ntags: [port]\n---\nThe ford.\n",
		"Old.md":  "---\ntags: [port]\n---\nAn old note.\n",
		"Quay.md": "---\ntags: [port]\n---\nThe quay.\n",
	} {
		if err := os.WriteFile(filepath.Join(p.dir, "vault", name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	waitTagMap(t, p, map[string][]string{"Bay.md": {"river"}, "Ford.md": {"port"}, "Old.md": {"port"}, "Quay.md": {"port"}})
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()
	rows, err := client.ListRows(ctx, connect.NewRequest(&v1.ConnectionCallServiceListRowsRequest{PluginId: "app", Operation: acp.OperationTask}))
	if err != nil || len(rows.Msg.GetRows()) != 1 {
		t.Fatalf("the rows of acp.task are %v, %v, want the one of the agent", rows, err)
	}
	row := rows.Msg.GetRows()[0]
	vaultID := getOpenVaultID(t, p)

	runAgentTask(ctx, t, client, row, listAgentModels(ctx, t, client, row)[0].GetValue(), &acp.TaskRequest{
		Prompt: "Tidy up the notes", Conversation: "tidy", VaultId: vaultID, ToolContext: map[string]string{"app/run": "run-tidy"},
	})

	want := []string{
		"create Delta.md", "move Quay.md Pier.md", "write Bay.md", "move Ford.md Water/Ford.md", "move Pier.md Water/Pier.md",
		"write Bay.md", "remove Old.md .trash/Old.md",
	}
	if got := listRunChanges(t, p, vaultID, "run-tidy"); !slices.Equal(got, want) {
		t.Errorf("the history of the run is\n%q, want\n%q", got, want)
	}
}

func listRunChanges(t *testing.T, p *phone, vaultID, run string) []string {
	t.Helper()
	answer := p.ask(t, numenv1connect.HistoryServiceListChangesProcedure, map[string]any{"vaultId": vaultID, "source": "HISTORY_SOURCE_AGENT"})
	listed, _ := answer["changes"].([]any)
	var changes []string
	for _, one := range slices.Backward(listed) {
		change, _ := one.(map[string]any)
		if change["run"] != run {
			continue
		}
		line, _ := change["kind"].(string)
		for _, key := range []string{"pathBefore", "path"} {
			if path, _ := change[key].(string); path != "" {
				line += " " + path
			}
		}
		changes = append(changes, line)
	}
	return changes
}
