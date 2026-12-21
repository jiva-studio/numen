package cli_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/cli"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

// openedVault stands for the vault the container opens as the window does: it answers the service of a plugin on the
// handler it gives and counts its closes.
type openedVault struct {
	shown  atomic.Pointer[domain.Vault]
	closed atomic.Int32
}

func (o *openedVault) open(_ context.Context, v domain.Vault, _ io.Writer) (cli.Served, error) {
	o.shown.Store(&v)
	return cli.Served{
		NewHandler: func(http.Handler, ...string) http.Handler {
			return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/md.numen.bees/CountHives" {
					http.NotFound(w, r)
					return
				}
				_, _ = io.WriteString(w, `{"hives":3}`)
			})
		},
		Close: func() error {
			o.closed.Add(1)
			return nil
		},
	}, nil
}

// getSocketPath is a socket path short enough for every system: a socket path is limited to about 100 bytes.
func getSocketPath(t *testing.T) string {
	t.Helper()
	dir, err := os.MkdirTemp("", "ns")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	return filepath.Join(dir, "serve.sock")
}

func (s *session) serve(ctx context.Context, opened *openedVault, socket string, out io.Writer, args ...string) error {
	return cli.Run(ctx, out, io.Discard, append(s.base, args...), func(where cli.Locations) cli.Session {
		stub := s.depsOver(where, s.parts(where))
		stub.Serve, stub.Socket = opened.open, socket
		return stub.session()
	})
}

func askSocket(t *testing.T, socket, path string) (string, error) {
	t.Helper()
	client := &http.Client{Transport: &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		var dialer net.Dialer
		return dialer.DialContext(ctx, "unix", socket)
	}}}
	request, err := http.NewRequestWithContext(t.Context(), http.MethodPost, "http://numen"+path, strings.NewReader("{}"))
	if err != nil {
		return "", err
	}
	answer, err := client.Do(request)
	if err != nil {
		return "", err
	}
	defer func() { _ = answer.Body.Close() }()
	body, err := io.ReadAll(answer.Body)
	return string(body), err
}

func waitForSocket(t *testing.T, socket string, done <-chan error) {
	t.Helper()
	for range 500 {
		select {
		case err := <-done:
			t.Fatalf("serve ended before it answered: %v", err)
		default:
		}
		if _, err := askSocket(t, socket, "/"); err == nil {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("serve did not answer on its socket")
}

func TestServe_AnswersThePluginServicesOnTheSocketUntilStopped(t *testing.T) {
	s := newSession(t)
	path := s.addVault("apiary")
	socket := getSocketPath(t)
	opened := &openedVault{}
	ctx, stop := context.WithCancel(t.Context())
	var out bytes.Buffer
	done := make(chan error, 1)
	go func() { done <- s.serve(ctx, opened, socket, &out, "serve", "apiary") }()
	waitForSocket(t, socket, done)

	if answer, err := askSocket(t, socket, "/md.numen.bees/CountHives"); err != nil || answer != `{"hives":3}` {
		t.Fatalf("the service answered %q, %v", answer, err)
	}
	if shown := opened.shown.Load(); shown == nil || shown.Path != path {
		t.Errorf("serve opened %+v, want the vault at %s", shown, path)
	}
	info, err := os.Stat(socket)
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Errorf("the socket is %v, %v; want it for this user alone", info, err)
	}
	stop()
	if err := <-done; err != nil {
		t.Fatalf("serve: %v", err)
	}
	if opened.closed.Load() != 1 {
		t.Errorf("the vault was closed %d times, want once", opened.closed.Load())
	}
	if !strings.Contains(out.String(), "serving apiary") || !strings.Contains(out.String(), socket) {
		t.Errorf("serve did not say where it serves:\n%s", out.String())
	}
	if _, err := os.Stat(socket); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the socket is left after serve ended: %v", err)
	}
}

func TestServe_RefusesASocketAnotherServeAnswersOn(t *testing.T) {
	s := newSession(t)
	s.addVault("apiary")
	socket := getSocketPath(t)
	ctx, stop := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- s.serve(ctx, &openedVault{}, socket, io.Discard, "serve", "apiary") }()
	waitForSocket(t, socket, done)

	second := &openedVault{}
	err := s.serve(t.Context(), second, socket, io.Discard, "serve", "apiary")
	if err == nil || !strings.Contains(err.Error(), "another numen serve answers") {
		t.Errorf("a second serve: %v; want a refusal", err)
	}
	if second.shown.Load() != nil {
		t.Error("the second serve opened the vault")
	}
	stop()
	if err := <-done; err != nil {
		t.Fatalf("serve: %v", err)
	}
}

func TestServe_ReplacesTheSocketOfAServeThatDidNotEnd(t *testing.T) {
	s := newSession(t)
	s.addVault("apiary")
	socket := getSocketPath(t)
	var config net.ListenConfig
	left, err := config.Listen(t.Context(), "unix", socket)
	if err != nil {
		t.Fatal(err)
	}
	left.(*net.UnixListener).SetUnlinkOnClose(false)
	if err := left.Close(); err != nil {
		t.Fatal(err)
	}
	ctx, stop := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- s.serve(ctx, &openedVault{}, socket, io.Discard, "serve", "apiary") }()
	waitForSocket(t, socket, done)
	stop()
	if err := <-done; err != nil {
		t.Fatalf("serve: %v", err)
	}
}

func TestServe_RefusesAVaultTheListDoesNotHold(t *testing.T) {
	s := newSession(t)
	opened := &openedVault{}
	if err := s.serve(t.Context(), opened, getSocketPath(t), io.Discard, "serve", "orchard"); err == nil {
		t.Fatal("serve of an unknown vault: error = nil")
	}
	if opened.shown.Load() != nil {
		t.Error("serve opened a vault the list does not hold")
	}
}
