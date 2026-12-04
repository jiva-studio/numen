// Package service wires the window tools of the plugin to the host and registers them.
package service

import (
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/hostcall"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/server"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/tools"
)

// Mount registers the window tools on s, using the vault and the window of the host the
// environment names.
func Mount(s *server.Server) error {
	return mount(s, tools.New(), connectHost(hostcall.ReadEnv()))
}

func connectHost(endpoint hostcall.Endpoint, err error) Host {
	if err != nil {
		return Host{}
	}
	client := host.NewHost(endpoint)
	files := func(vault domain.VaultID) host.FileReader { return client.Files.With(vault) }
	return Host{GetFiles: files, Window: client.Window}
}

func mount(s *server.Server, registry *tools.Registry, on Host) error {
	if err := RegisterTools(registry, on); err != nil {
		return err
	}
	registry.Mount(s)
	return nil
}
