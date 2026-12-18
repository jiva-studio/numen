package command_test

import (
	"context"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport/pluginhost"

	"github.com/jiva-studio/numen/libs/core/kernel/usecase/pluginmanifest"

	"connectrpc.com/connect"

	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/window/command"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/commandbridge"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
)

const repositoryPlugins = "../../../../../../../plugins"

func newRepositoryHandler(b *testing.B) *command.Handler {
	b.Helper()
	host := pluginhost.New(b, testsupport.GetMachine(), "desktop.notes", repositoryPlugins)
	b.Cleanup(func() {
		if err := host.Management.Teardown.TeardownAll(context.WithoutCancel(b.Context()), 0); err != nil {
			b.Error(err)
		}
	})
	if err := host.Management.Discovery.Discover(); err != nil {
		b.Fatal(err)
	}
	manifests := pluginmanifest.Open(host.Management.Registry, plugin.NewServingLookups(host.Management.Registry, host.Management.Requirements), host.Supervision.Failures)
	commands := newUseCases(manifests, commandbridge.Open(pluginhost.Join(host)), host.Management.ContentTypes, nil)
	return newHandler(commands.withVersions(&versionItems{}))
}

func BenchmarkListCommandItems_OfASharedCommandOverTheRepositoryPlugins(b *testing.B) {
	handler := newRepositoryHandler(b)
	request := connect.NewRequest(&v1.ListCommandItemsRequest{
		Path: "scans/page.png", Commands: []*v1.PluginCommandId{{PluginId: "md.numen.engines.ocr", Command: "app:file.createText"}},
	})
	for b.Loop() {
		res, err := handler.ListCommandItems(b.Context(), request)
		if err != nil || res.Msg.GetLists()[0].GetError() != v1.ErrorCode_ERROR_CODE_UNSPECIFIED {
			b.Fatalf("got %v, %v", res, err)
		}
	}
}

func BenchmarkListCommands_OverTheRepositoryPlugins(b *testing.B) {
	handler := newRepositoryHandler(b)
	request := connect.NewRequest(&v1.ListCommandsRequest{})
	for b.Loop() {
		if _, err := handler.ListCommands(b.Context(), request); err != nil {
			b.Fatal(err)
		}
	}
}
