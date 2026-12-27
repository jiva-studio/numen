package core_test

import (
	"context"
	"encoding/json"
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
// whose link followed a rename and a note whose links changed, and no note of a call that failed.
func TestTheHistoryNamesEveryNoteARunOfTheAgentChanged(t *testing.T) {
	stand := startComputeStandIn(t)
	stand.compute.SetChatModels(fakecompute.ChatModelInfo{ID: "example/heron-small", Name: "Heron Small"})
	stand.compute.SetReplies(
		fakecompute.Reply{ToolCalls: []fakecompute.ToolCall{{Name: "note_create", Arguments: `{"title":"Delta","text":"The delta."}`}}},
		fakecompute.Reply{ToolCalls: []fakecompute.ToolCall{{Name: "note_write", Arguments: `{"path":"Nowhere.md","text":"Nothing."}`}}},
		fakecompute.Reply{ToolCalls: []fakecompute.ToolCall{{Name: "note_rename", Arguments: `{"path":"Quay.md","title":"Pier"}`}}},
		fakecompute.Reply{ToolCalls: []fakecompute.ToolCall{{Name: "note_move", Arguments: `{"paths":["Ford.md","Pier.md"],"folder":"Water"}`}}},
		fakecompute.Reply{ToolCalls: []fakecompute.ToolCall{{Name: "tag_rename", Arguments: `{"from":"river","to":"River"}`}}},
		fakecompute.Reply{ToolCalls: []fakecompute.ToolCall{{Name: "link_add", Arguments: `{"links":[{"from":"Water/Ford.md","address":"Delta","role":"jump"}]}`}}},
		fakecompute.Reply{ToolCalls: []fakecompute.ToolCall{{Name: "link_update", Arguments: `{"from":"Water/Ford.md","address":"Delta","label":"downstream"}`}}},
		fakecompute.Reply{ToolCalls: []fakecompute.ToolCall{{Name: "link_remove", Arguments: `{"from":"Water/Ford.md","address":"Delta"}`}}},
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
		"write Bay.md", "write Water/Ford.md", "write Water/Ford.md", "write Water/Ford.md", "remove Old.md .trash/Old.md",
	}
	if got := listRunChanges(t, p, vaultID, "run-tidy"); !slices.Equal(got, want) {
		t.Errorf("the history of the run is\n%q, want\n%q", got, want)
	}
}

func listRunChanges(t *testing.T, p *phone, vaultID, run string) []string {
	t.Helper()
	answer := p.ask(t, numenv1connect.HistoryServiceListChangesProcedure, map[string]any{"vaultId": vaultID, "source": "HISTORY_SOURCE_AGENT"})
	data, err := json.Marshal(answer)
	if err != nil {
		t.Fatal(err)
	}
	var history struct {
		Changes []struct {
			ChangeSet  string `json:"changeSet"`
			Kind       string `json:"kind"`
			Path       string `json:"path"`
			PathBefore string `json:"pathBefore"`
		} `json:"changes"`
	}
	if err := json.Unmarshal(data, &history); err != nil {
		t.Fatal(err)
	}
	var changes []string
	for _, change := range slices.Backward(history.Changes) {
		if change.ChangeSet != run {
			continue
		}
		line := change.Kind
		for _, path := range []string{change.PathBefore, change.Path} {
			if path != "" {
				line += " " + path
			}
		}
		changes = append(changes, line)
	}
	return changes
}
