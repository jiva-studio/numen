package container_test

import (
	"context"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/container"
)

func TestOpenPluginRoles_RefusesABuiltInPluginWhoseManifestCannotBeRead(t *testing.T) {
	t.Parallel()
	_, _, err := container.OpenPluginRoles(container.NewResources(), container.PluginHostRequest{
		Target: "desktop.notes", Report: func(error) {},
		RegisterBuiltIn: func(registrar container.BuiltInRegistrar) error {
			return registrar.RegisterBuiltIn([]byte("{"), nil, nil)
		},
	})

	if err == nil {
		t.Fatal("a built-in plugin with an unreadable manifest was registered")
	}
}

func TestOpenPluginRoles_OpensTheAccountWhenAsked(t *testing.T) {
	t.Parallel()
	var follow func(context.Context)

	_, _, err := container.OpenPluginRoles(container.NewResources(), container.PluginHostRequest{
		Target: "desktop.notes", Report: func(error) {},
		OnAccount: func(got func(context.Context)) { follow = got },
	})

	if err != nil {
		t.Fatal(err)
	}
	if follow == nil {
		t.Fatal("the host gave the application nothing to follow the account with")
	}
}
