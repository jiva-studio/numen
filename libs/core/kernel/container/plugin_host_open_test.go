package container_test

import (
	"context"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/container"
)

func TestOpenPluginHost_RefusesABuiltInPluginWhoseManifestCannotBeRead(t *testing.T) {
	_, err := container.OpenPluginHost(container.NewResources(), container.PluginHostRequest{
		Target: "desktop.editor", Report: func(error) {},
		BuiltIn: []container.BuiltInPlugin{{Manifest: []byte("{")}},
	})

	if err == nil {
		t.Fatal("a built-in plugin with an unreadable manifest was registered")
	}
}

func TestOpenPluginHost_HandsTheAccountToTheApplicationBeforeItReturns(t *testing.T) {
	var follow func(context.Context)

	host, err := container.OpenPluginHost(container.NewResources(), container.PluginHostRequest{
		Target: "desktop.editor", Report: func(error) {},
		OnAccount: func(got func(context.Context)) { follow = got },
	})

	if err != nil {
		t.Fatal(err)
	}
	if follow == nil {
		t.Fatal("the host gave the application nothing to follow the account with")
	}
	if err := host.StopRevoked(t.Context()); err != nil {
		t.Errorf("a host with no revocation list failed to stop revoked plugins: %v", err)
	}
}
