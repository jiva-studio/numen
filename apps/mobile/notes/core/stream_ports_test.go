package core_test

import (
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/apps/mobile/notes/core"
	"github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1/numenv1connect"
	chatapi "github.com/jiva-studio/numen/plugins/agents-chat-history/backend/api"
)

const openStreamPort = "/phone/OpenStreamPort"

func (p *phone) openStreamPort(t *testing.T, index int) *phone {
	t.Helper()
	port, isNumber := p.ask(t, openStreamPort, map[string]any{"index": index})["port"].(float64)
	if !isNumber || port == 0 {
		t.Fatalf("OpenStreamPort %d answered the port %v", index, port)
	}
	return &phone{core: p.core, keys: p.keys, dir: p.dir, port: int(port)}
}

func (p *phone) sendAs(t *testing.T, method, path, authorization string) (status int, allowedOrigin string) {
	t.Helper()
	url := fmt.Sprintf("http://127.0.0.1:%d%s", p.port, path)
	req, err := http.NewRequestWithContext(t.Context(), method, url, strings.NewReader("{}"))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Origin", "https://a-page-somebody-opened.example")
	req.Header.Set("Content-Type", "application/json")
	if authorization != "" {
		req.Header.Set("Authorization", authorization)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("asking %s: %v", path, err)
	}
	if err := res.Body.Close(); err != nil {
		t.Fatal(err)
	}
	return res.StatusCode, res.Header.Get("Access-Control-Allow-Origin")
}

func TestAStreamPortHasTheProtectionOfThePortOfTheCore(t *testing.T) {
	p := startPhone(t, t.TempDir(), newMemoryKeyVault())
	token := "Bearer " + p.core.Token()
	otherToken := "Bearer " + strings.Repeat("0", len(p.core.Token()))
	listFiles := numenv1connect.FileServiceListFilesProcedure

	for name, port := range map[string]*phone{"the port of the core": p, "a stream port": p.openStreamPort(t, 0)} {
		for _, test := range []struct {
			name, method, path, authorization string
			want                              int
		}{
			{"no token", http.MethodPost, listFiles, "", http.StatusUnauthorized},
			{"another token", http.MethodPost, listFiles, otherToken, http.StatusUnauthorized},
			{"the token", http.MethodPost, listFiles, token, http.StatusOK},
			{"a call the phone does not serve", http.MethodPost, "/numen.v1.NoteService/RenameNote", token, http.StatusNotFound},
			{"a preflight", http.MethodOptions, listFiles, "", http.StatusNoContent},
		} {
			status, allowedOrigin := port.sendAs(t, test.method, test.path, test.authorization)
			if status != test.want {
				t.Errorf("%s: %s answered %d, want %d", name, test.name, status, test.want)
			}
			if allowedOrigin != core.Page {
				t.Errorf("%s: %s allows the origin %q, want %q", name, test.name, allowedOrigin, core.Page)
			}
		}
	}
}

func TestAStreamPortIsOpenedOnlyWithTheToken(t *testing.T) {
	p := startPhone(t, t.TempDir(), newMemoryKeyVault())

	if status, answer := p.send(t, openStreamPort, map[string]any{"index": 0}, false); status != http.StatusNotFound {
		t.Errorf("OpenStreamPort without the token answered %d: %s, want %d", status, answer, http.StatusNotFound)
	}
	// The next index is refused while no port is open.
	if status, answer := p.send(t, openStreamPort, map[string]any{"index": 1}, true); status != http.StatusBadRequest {
		t.Errorf("OpenStreamPort 1 before 0 answered %d: %s, want %d", status, answer, http.StatusBadRequest)
	}
}

func TestStreamPortsAreOpenedInOrderAndStayOpen(t *testing.T) {
	p := startPhone(t, t.TempDir(), newMemoryKeyVault())

	first, second := p.openStreamPort(t, 0), p.openStreamPort(t, 1)
	if first.port == p.port || second.port == p.port || first.port == second.port {
		t.Errorf("the stream ports are %d and %d beside the port %d of the core, want three ports", first.port, second.port, p.port)
	}
	if again := p.openStreamPort(t, 0); again.port != first.port {
		t.Errorf("OpenStreamPort 0 answered %d and then %d", first.port, again.port)
	}
	for _, body := range []any{map[string]any{"index": -1}, map[string]any{"index": 3}, "one"} {
		if status, answer := p.send(t, openStreamPort, body, true); status != http.StatusBadRequest {
			t.Errorf("OpenStreamPort of %v answered %d: %s, want %d", body, status, answer, http.StatusBadRequest)
		}
	}
}

func TestStopEndsAStreamOfAStreamPort(t *testing.T) {
	p := startPhone(t, t.TempDir(), newMemoryKeyVault())
	port := p.openStreamPort(t, 0).port
	path := "/" + p.core.GetServiceName("chatHistory") + "/" + chatapi.MethodWatchChanges
	body := fmt.Sprintf(`{"vaultId":%q,"revision":%d}`, getOpenVaultID(t, p), 1<<53-1)
	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, fmt.Sprintf("http://127.0.0.1:%d%s", port, path), strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+p.core.Token())
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "text/event-stream")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("WatchChanges on a stream port: %v", err)
	}
	defer func() {
		if err := res.Body.Close(); err != nil {
			t.Error(err)
		}
	}()
	if _, err := io.ReadFull(res.Body, make([]byte, len("data:"))); err != nil || res.StatusCode != http.StatusOK {
		t.Fatalf("WatchChanges on a stream port answered %d and ended before its first event: %v", res.StatusCode, err)
	}

	http.DefaultClient.CloseIdleConnections()
	if err := p.core.Stop(); err != nil {
		t.Fatalf("Stop() with a stream open on a stream port = %v, want nil", err)
	}
	if _, err := io.Copy(io.Discard, res.Body); err != nil {
		t.Logf("the stream ended with %v", err)
	}
	var dialer net.Dialer
	if conn, err := dialer.DialContext(t.Context(), "tcp", fmt.Sprintf("127.0.0.1:%d", port)); err == nil {
		t.Errorf("the stream port %d takes a connection after Stop", port)
		if err := conn.Close(); err != nil {
			t.Error(err)
		}
	}
}
