package modelcalls

import (
	"context"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
	"github.com/jiva-studio/numen/libs/shared/note/domain"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/connection"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/modelcall"
	"github.com/jiva-studio/numen/libs/core/kernel/port/connectionport"
)

func TestProviderCallsAreScopedToTheirLiveConnection(t *testing.T) {
	const providerID = "md.example.provider"
	vault := domain.VaultID("v1")
	revision := 1
	calls := &Calls{
		active: newActiveCalls(func() domain.VaultID { return vault }),
		resolve: func(id string) (connection.Resolution, error) {
			return connection.Resolution{
				ID: id, PluginID: providerID, Revision: revision,
				Declaration: manifest.ConnectionType{Operations: []string{"acp.task"}},
			}, nil
		},
	}
	ask := callRequest{callerPluginID: "md.example.view", operation: "acp.task"}
	first, err := calls.resolve("c1")
	if err != nil {
		t.Fatal(err)
	}
	do := calls.active.track(ask, first, func(context.Context, connectionport.Provider, modelcall.ProviderCall) ([]byte, error) {
		call, ok := calls.GetActiveCall(providerID, "")
		if !ok || call.OwnerID != ask.callerPluginID || !call.IsWindow || call.VaultID != vault || call.ConnectionID != first.ID {
			t.Fatalf("live call: %+v", call)
		}
		vault = "v2"
		second := first
		second.ID = "c2"
		finish := calls.active.start(ask, second, false)
		defer finish()
		if _, ok := calls.GetActiveCall(providerID, ""); ok {
			t.Fatal("ambiguous provider")
		}
		if got, ok := calls.GetActiveCall(providerID, "c1"); !ok || got != call {
			t.Fatal("another call replaced the original")
		}
		if got, ok := calls.GetActiveCall(providerID, "c2"); !ok || got.IsWindow || got.VaultID != vault {
			t.Fatal("nested call inherited the window or vault")
		}
		if _, ok := calls.GetActiveCall("md.example.other", "c1"); ok {
			t.Fatal("different provider")
		}
		revision++
		if _, ok := calls.GetActiveCall(providerID, "c1"); ok {
			t.Fatal("outdated connection")
		}
		return nil, nil
	})
	if _, err := do(modelcall.WithWindowCall(t.Context()), nil, modelcall.ProviderCall{}); err != nil {
		t.Fatal(err)
	}
	revision--
	if _, ok := calls.GetActiveCall(providerID, "c1"); ok {
		t.Fatal("completed call")
	}
}

func TestProviderCallsRejectAmbiguousConnection(t *testing.T) {
	active := newActiveCalls(func() domain.VaultID { return "v1" })
	resolved := connection.Resolution{ID: "c1", PluginID: "provider", Revision: 1}
	first := active.start(callRequest{callerPluginID: "view"}, resolved, true)
	defer first()
	second := active.start(callRequest{callerPluginID: "backend"}, resolved, false)
	if _, ok := active.getCall("provider", "c1"); ok {
		t.Fatal("connection shared by two callers")
	}
	second()
	if call, ok := active.getCall("provider", "c1"); !ok || call.OwnerID != "view" {
		t.Fatal("remaining call disappeared")
	}
}
