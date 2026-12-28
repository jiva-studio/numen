package command

import (
	"context"
	"testing"

	"connectrpc.com/connect"

	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
)

func TestListCommandItemsListsForTheFileAndRunReceivesThePickedID(t *testing.T) {
	registry := newRegistry(t)
	run := func(_ context.Context, request Request) (Result, error) {
		return Result{Message: request.ItemID}, nil
	}
	list := func(_ context.Context, path string) ([]Item, error) {
		if path == "audio.wav" {
			return []Item{{ID: "local", Title: "command.onThisDevice", Params: map[string]string{"model": "Parakeet"}}}, nil
		}
		return nil, nil
	}
	if err := registry.AddWithItems("transcribe", run, list); err != nil {
		t.Fatal(err)
	}
	service := service{handler: registry}
	request := &v1.PluginCommandServiceListCommandItemsRequest{Command: "transcribe", Path: "audio.wav"}
	response, err := service.ListCommandItems(t.Context(), connect.NewRequest(request))
	if err != nil {
		t.Fatal(err)
	}
	items := response.Msg.GetItems()
	if !response.Msg.GetHasItems() || len(items) != 1 || items[0].GetId() != "local" || items[0].GetTitle() != "command.onThisDevice" ||
		items[0].GetParams()["model"] != "Parakeet" {
		t.Fatalf("list response = %v, want the local item", response.Msg)
	}
	ran, err := service.RunCommand(t.Context(), connect.NewRequest(&v1.RunCommandRequest{
		Command: request.GetCommand(), Path: request.GetPath(), ItemId: items[0].GetId(),
	}))
	if err != nil || ran.Msg.GetMessage() != "local" {
		t.Fatalf("run response = %v, %v, want the local item ID", ran, err)
	}

	for _, command := range []string{"greet", "transcribe"} {
		empty, err := service.ListCommandItems(t.Context(), connect.NewRequest(&v1.PluginCommandServiceListCommandItemsRequest{
			Command: command, Path: "notes.md",
		}))
		if err != nil || len(empty.Msg.GetItems()) != 0 || empty.Msg.GetHasItems() != (command == "transcribe") {
			t.Errorf("list response for %q = %v, %v", command, empty, err)
		}
	}
}
