package service

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/hostcall"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/performance"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/server"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/server/servertest"
	"github.com/jiva-studio/numen/plugins/readers-pdf/backend/api"
	"github.com/jiva-studio/numen/plugins/readers-pdf/backend/internal/testsupport"
	"github.com/jiva-studio/numen/plugins/readers-pdf/backend/usecase/extract"
)

func newEnvHandler(t *testing.T, vars map[string]string) (http.Handler, error) {
	t.Helper()
	t.Setenv(hostcall.HostPortEnv, "")
	for name, value := range vars {
		t.Setenv(name, value)
	}
	app := NewApp()
	handler, err := servertest.NewHandler(vars, app.Mount)
	if err == nil && app.follower == nil {
		t.Error("mounting left the app without a follower for file changes")
	}
	return handler, err
}

func postDocument(t *testing.T, baseURL, token, body string) int {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, baseURL+"/"+api.Service+"/GetDocument", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if closeErr := res.Body.Close(); closeErr != nil {
			t.Error(closeErr)
		}
	}()
	return res.StatusCode
}

// The handler a host that links the plugin in answers the document API with the token it was given
// and rejects a call without it.
func TestTheLinkedHandlerAnswersTheDocumentAPI(t *testing.T) {
	handler, err := newEnvHandler(t, map[string]string{
		"NUMEN_PLUGIN_TOKEN": "linked-token",
		"NUMEN_HOST_PORT":    "1",
	})
	if err != nil {
		t.Fatalf("Mount: %v", err)
	}
	web := httptest.NewServer(handler)
	defer web.Close()

	if status := postDocument(t, web.URL, "", `{"path":"tiny.pdf"}`); status != http.StatusUnauthorized {
		t.Fatalf("GetDocument without the token = %d, want 401", status)
	}
	if status := postDocument(t, web.URL, "linked-token", `{}`); status != http.StatusBadRequest {
		t.Fatalf("GetDocument with no path = %d, want 400", status)
	}
	command, err := http.NewRequestWithContext(t.Context(), http.MethodPost, web.URL+"/numen.v1.PluginCommandService/RunCommand", strings.NewReader(`{}`))
	if err != nil {
		t.Fatal(err)
	}
	command.Header.Set("Content-Type", "application/json")
	command.Header.Set("Authorization", "Bearer linked-token")
	result, err := http.DefaultClient.Do(command)
	if err != nil {
		t.Fatal(err)
	}
	if err := result.Body.Close(); err != nil {
		t.Fatal(err)
	}
	if result.StatusCode != http.StatusOK {
		t.Errorf("RunCommand = %d, want 200", result.StatusCode)
	}
	pageReq, err := http.NewRequestWithContext(t.Context(), http.MethodGet, web.URL+"/plugin/pages/0", nil)
	if err != nil {
		t.Fatal(err)
	}
	pageReq.Header.Set("Authorization", "Bearer linked-token")
	pageRes, err := http.DefaultClient.Do(pageReq)
	if err != nil {
		t.Fatal(err)
	}
	if closeErr := pageRes.Body.Close(); closeErr != nil {
		t.Error(closeErr)
	}
	if pageRes.StatusCode != http.StatusBadRequest {
		t.Fatalf("GET /plugin/pages/0 = %d, want 400", pageRes.StatusCode)
	}
	if _, err := newEnvHandler(t, map[string]string{"NUMEN_PLUGIN_TOKEN": "linked-token"}); !errors.Is(err, hostcall.ErrNoHost) {
		t.Fatalf("Mount without host port = %v, want ErrNoHost", err)
	}
}

func TestConfigureChangesTheMountedWorkerLimit(t *testing.T) {
	hostServer := httptest.NewServer(http.NotFoundHandler())
	defer hostServer.Close()
	endpoint := hostcall.Endpoint{BaseURL: hostServer.URL, Token: "test"}
	workers := testsupport.NewWorkers(t)
	workers.SetWorkers(1, 1)
	srv := server.New()
	defer func() {
		if err := srv.Close(); err != nil {
			t.Error(err)
		}
	}()
	if _, err := mountClients(srv, host.NewHost(endpoint), host.NewTextClient(endpoint),
		host.NewStoreClient(endpoint), testsupport.NewQueue(), workers); err != nil {
		t.Fatal(err)
	}
	for _, change := range []struct {
		threads string
		want    int
	}{
		{threads: "4", want: 4},
		{threads: "1", want: 1},
	} {
		ok, err := srv.Lifecycle().ApplyConfig(t.Context(), map[string]string{performance.ThreadsKey: change.threads})
		if err != nil || !ok {
			t.Fatalf("Configure(%s) = %v, %v", change.threads, ok, err)
		}
		if got := workers.GetWorkers(); got != change.want {
			t.Errorf("Configure(%s) left %d workers, want %d", change.threads, got, change.want)
		}
	}
}

func TestServerCloseClosesTheTextWriter(t *testing.T) {
	space := newTinySpace(t, "vault")
	spaces := testsupport.NewSpaces(space)
	writer := testsupport.NewWriter(t, spaces, testsupport.NewQueue(), testsupport.NewWorkers(t))
	srv := server.New()
	follower := testsupport.NewFollower(t, spaces, writer, func(what string, err error) { t.Errorf("%s: %v", what, err) })
	if err := mount(srv, newReader(t, spaces), writer, follower, func(string, error) {}); err != nil {
		t.Fatalf("mount: %v", err)
	}
	if err := srv.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	follower.Wake(t.Context(), "vault")
	follower.Wait()
	if queries := space.Feed.ListQueries(); len(queries) != 0 {
		t.Errorf("the follower asked for %v after server Close", queries)
	}
	testsupport.CreateText(t, writer, extract.Request{Vault: "vault", Path: "tiny.pdf"})
	if puts := space.Texts.ListPuts(); len(puts) != 0 {
		t.Fatalf("versions after server Close = %v, want none", puts)
	}
}

type waitingVault struct {
	canceled chan struct{}
	release  chan struct{}
}

func (v waitingVault) GetVault(ctx context.Context) (domain.Vault, error) {
	<-ctx.Done()
	close(v.canceled)
	<-v.release
	return domain.Vault{}, ctx.Err()
}

func TestServerCloseCancelsAndWaitsForTheShownVault(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		srv := server.New()
		shown := waitingVault{canceled: make(chan struct{}), release: make(chan struct{})}
		followShownVault(srv, shown, nil)
		synctest.Wait()
		done := make(chan error, 1)
		go func() { done <- srv.Close() }()
		synctest.Wait()
		if len(done) != 0 {
			t.Error("Close returned before the vault lookup ended")
		}
		select {
		case <-shown.canceled:
		default:
			t.Error("Close did not cancel the vault lookup")
		}
		close(shown.release)
		if err := <-done; err != nil {
			t.Error(err)
		}
	})
}

// A linked handler connects to the host at the port set in its variables.
func TestTheLinkedHandlerReachesTheHostOfItsVariables(t *testing.T) {
	asked := make(chan struct{}, 1)
	hostServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/GetHostVault") {
			asked <- struct{}{}
		}
		http.NotFound(w, r)
	}))
	defer hostServer.Close()
	port := hostServer.URL[strings.LastIndex(hostServer.URL, ":")+1:]

	handler, err := newEnvHandler(t, map[string]string{"NUMEN_PLUGIN_TOKEN": "linked-token", "NUMEN_HOST_PORT": port})
	if err != nil {
		t.Fatalf("Mount: %v", err)
	}
	web := httptest.NewServer(handler)
	defer web.Close()

	select {
	case <-asked:
	case <-time.After(5 * time.Second):
		t.Fatal("the linked handler did not ask for the shown vault at startup")
	}
	status := postDocument(t, web.URL, "linked-token", `{"path":"books/tiny.pdf"}`)

	if status != http.StatusNotFound {
		t.Fatalf("GetDocument = %d, want 404", status)
	}
}
