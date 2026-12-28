package transport

import (
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapterlib/wire/wiretest"
	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
)

func TestCheckPluginProtocol_RejectsUnsupportedProtocol(t *testing.T) {
	newer := manifest.ProtocolVersion + 1
	endpoint := Endpoint{Host: "127.0.0.1", Port: wiretest.ServePing(t, int32(newer)), Token: ""}
	declared := manifest.Manifest{ID: "md.numen.newer", Protocol: manifest.Protocol(newer)}

	err := CheckPluginProtocol(t.Context(), NewClients().Get(endpoint), declared, endpoint)
	if !errors.Is(err, manifest.ErrUnsupportedProtocol) || !strings.Contains(err.Error(), "this host uses 1") {
		t.Fatalf("CheckPluginProtocol() = %v, want %v naming the host's protocol", err, manifest.ErrUnsupportedProtocol)
	}
}

func TestCheckPluginProtocolNamesAPluginThatDoesNotAnswerPing(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	t.Cleanup(srv.Close)
	addr, ok := srv.Listener.Addr().(*net.TCPAddr)
	if !ok {
		t.Fatalf("expected *net.TCPAddr, got %T", srv.Listener.Addr())
	}
	endpoint := Endpoint{Host: "127.0.0.1", Port: addr.Port, Token: ""}

	err := CheckPluginProtocol(t.Context(), NewClients().Get(endpoint), manifest.Manifest{ID: "md.numen.silent"}, endpoint)
	if err == nil || !strings.Contains(err.Error(), "ping plugin md.numen.silent") {
		t.Fatalf("CheckPluginProtocol() = %v, want the ping failure naming the plugin", err)
	}
}
