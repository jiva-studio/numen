package core_test

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"connectrpc.com/connect"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/contracts/acp"
	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
	"github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1/numenv1connect"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/fakecompute"
)

// sendAgentMessage sends a message of the conversation about the vault to the one agent of the phone.
func sendAgentMessage(ctx context.Context, t *testing.T, p *phone, vaultID, conversation, prompt string) {
	t.Helper()
	client := numenv1connect.NewConnectionCallServiceClient(
		&http.Client{Transport: bearerTransport{token: p.core.Token()}}, fmt.Sprintf("http://127.0.0.1:%d", p.port),
	)
	rows, err := client.ListRows(ctx, connect.NewRequest(&v1.ConnectionCallServiceListRowsRequest{PluginId: "app", Operation: acp.OperationTask}))
	if err != nil || len(rows.Msg.GetRows()) != 1 {
		t.Fatalf("the rows of acp.task are %v, %v, want the one of the agent", rows, err)
	}
	row := rows.Msg.GetRows()[0]
	runAgentTask(ctx, t, client, row, listAgentModels(ctx, t, client, row)[0].GetValue(), &acp.TaskRequest{
		Prompt: prompt, Conversation: conversation, VaultId: vaultID,
	})
}

// The plugins of a phone run inside its core, so stopping the core stops the agent between the two messages.
func TestThePhoneAgentContinuesTheConversationAfterItsPluginStopped(t *testing.T) {
	stand := startComputeStandIn(t)
	stand.compute.SetChatModels(fakecompute.ChatModelInfo{ID: "example/heron-small", Name: "Heron Small"})
	stand.compute.SetReplies(fakecompute.Reply{Text: "The heron nests by the reeds."}, fakecompute.Reply{Text: "In March."})
	first, _ := startPhoneOnCompute(t, stand)
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()

	sendAgentMessage(ctx, t, first, getOpenVaultID(t, first), "herons", "Where does the heron nest?")
	if err := first.core.Stop(); err != nil {
		t.Fatal(err)
	}
	second := startPhone(t, first.dir, first.keys)
	sendAgentMessage(ctx, t, second, getOpenVaultID(t, second), "herons", "And when?")

	sent := stand.compute.ListChatRequests()
	last := string(sent[len(sent)-1].Body)
	for _, want := range []string{"Where does the heron nest?", "The heron nests by the reeds.", "And when?"} {
		if !strings.Contains(last, want) {
			t.Errorf("the request after the restart holds no %q: %s", want, last)
		}
	}
}
