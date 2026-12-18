package service_test

import (
	"net"
	"strconv"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/hostcall"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/server"
	"github.com/jiva-studio/numen/plugins/agents-tools-vault/backend/service"
)

func getClosedPort(t *testing.T) string {
	t.Helper()
	// A port nothing listens on: the host the core gives the plugin, which answers no call.
	var config net.ListenConfig
	listener, err := config.Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	address, isTCP := listener.Addr().(*net.TCPAddr)
	if !isTCP {
		t.Fatalf("listening on %v, want a TCP address", listener.Addr())
	}
	port := address.Port
	if err := listener.Close(); err != nil {
		t.Fatal(err)
	}
	return strconv.Itoa(port)
}

func TestMountUsesTheHostTheCoreGaveThePluginAndNotTheEnvironment(t *testing.T) {
	t.Setenv(hostcall.HostPortEnv, "")
	var warnings []error

	_, err := server.NewLinkedHandler(map[string]string{hostcall.PluginTokenEnv: "plugin-token", hostcall.HostPortEnv: getClosedPort(t)}, func(s *server.Server) error {
		return service.Mount(s, func(err error) { warnings = append(warnings, err) })
	})

	if err != nil {
		t.Fatalf("mount: %v", err)
	}
	if len(warnings) != 1 {
		t.Errorf("warnings = %v, want the one of the functions the host did not list", warnings)
	}
}

func TestMountNeedsAHost(t *testing.T) {
	t.Setenv(hostcall.HostPortEnv, getClosedPort(t))

	_, err := server.NewLinkedHandler(map[string]string{hostcall.PluginTokenEnv: "plugin-token"}, func(s *server.Server) error {
		return service.Mount(s, func(error) {})
	})

	if err == nil {
		t.Error("Mount took the host from the environment, not from what the core gave the plugin")
	}
}
