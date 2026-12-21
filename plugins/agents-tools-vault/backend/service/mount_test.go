package service_test

import (
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"sync/atomic"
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

	_, err := server.NewLinkedHandler(map[string]string{hostcall.PluginTokenEnv: "plugin-token", hostcall.HostPortEnv: getClosedPort(t)}, service.Mount)

	if err != nil {
		t.Fatalf("mount: %v", err)
	}
}

// The host knows the token of a plugin only once the plugin is mounted, so a call made while mounting is refused.
func TestMountAsksTheHostNothing(t *testing.T) {
	t.Setenv(hostcall.HostPortEnv, "")
	var calls atomic.Int64
	host := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		w.WriteHeader(http.StatusUnauthorized)
	}))
	t.Cleanup(host.Close)
	address, err := url.Parse(host.URL)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := server.NewLinkedHandler(map[string]string{hostcall.PluginTokenEnv: "plugin-token", hostcall.HostPortEnv: address.Port()}, service.Mount); err != nil {
		t.Fatalf("mount: %v", err)
	}

	if got := calls.Load(); got != 0 {
		t.Errorf("the host got %d calls while the plugin was mounted, want none", got)
	}
}

func TestMountNeedsAHost(t *testing.T) {
	t.Setenv(hostcall.HostPortEnv, getClosedPort(t))

	_, err := server.NewLinkedHandler(map[string]string{hostcall.PluginTokenEnv: "plugin-token"}, service.Mount)

	if err == nil {
		t.Error("Mount took the host from the environment, not from what the core gave the plugin")
	}
}
