package mcpserver

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/jsonrpc"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

type sourceStub struct{ sentences string }

func (sourceStub) Sync(context.Context) {}

func (s sourceStub) GetInstructions() string { return s.sentences }

func sendInitialize(t *testing.T, conn sdk.Connection, number int) *jsonrpc.Response {
	t.Helper()
	id, err := jsonrpc.MakeID(float64(number))
	if err != nil {
		t.Fatal(err)
	}
	params := json.RawMessage(`{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"orchard","version":"1"}}`)
	if err := conn.Write(t.Context(), &jsonrpc.Request{ID: id, Method: "initialize", Params: params}); err != nil {
		t.Fatal(err)
	}
	msg, err := conn.Read(t.Context())
	if err != nil {
		t.Fatalf("initialize %d: %v", number, err)
	}
	response, ok := msg.(*jsonrpc.Response)
	if !ok {
		t.Fatalf("initialize %d returned %T", number, msg)
	}
	return response
}

func TestInitializeReturnsTheInstructionsOnceAndThenAnError(t *testing.T) {
	t.Parallel()
	server := New()
	server.Offer(sourceStub{sentences: "Pick a fruit before you name its tree."})
	serverSide, clientSide := sdk.NewInMemoryTransports()
	if _, err := server.GetServer().Connect(t.Context(), serverSide, nil); err != nil {
		t.Fatal(err)
	}
	conn, err := clientSide.Connect(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { closeAndCheck(t, conn) })

	first := sendInitialize(t, conn, 1)
	second := sendInitialize(t, conn, 2)

	if first.Error != nil {
		t.Fatalf("the first initialize returned the error %v", first.Error)
	}
	var result sdk.InitializeResult
	if err := json.Unmarshal(first.Result, &result); err != nil {
		t.Fatal(err)
	}
	const want = "These tools work on one Numén vault: markdown notes in a folder, connected by links, " +
		"and the books, PDFs and recordings stored in the same folder.\n\nPick a fruit before you name its tree."
	if result.Instructions != want {
		t.Errorf("the first initialize returned the instructions %q, want %q", result.Instructions, want)
	}
	if second.Error == nil {
		t.Errorf("a second initialize returned %s, want an error", second.Result)
	}
}
