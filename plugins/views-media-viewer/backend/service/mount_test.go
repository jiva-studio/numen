package service

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/hosttest"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/hostcall"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/server"
	"github.com/jiva-studio/numen/plugins/views-media-viewer/backend/api"
	"github.com/jiva-studio/numen/plugins/views-media-viewer/backend/usecase/save"
)

func readFixture[T any](t *testing.T, kind string) T {
	t.Helper()
	raw, err := os.ReadFile("../../testdata/api/SaveRecording." + kind + ".json")
	if err != nil {
		t.Fatal(err)
	}
	var value T
	if err := json.Unmarshal(raw, &value); err != nil {
		t.Fatal(err)
	}
	return value
}

func TestSaveRecordingCreatesTheCapturedBytesInTheVault(t *testing.T) {
	req := readFixture[api.SaveRequest](t, "request")
	want := readFixture[api.SaveResponse](t, "response")
	vault := hosttest.CreateOnDisk(t, req.VaultID, map[string]string{"Talks/First.md": "# First"})
	recorder := save.New(func(id domain.VaultID) save.Files { return vault.With(id) })
	saved, err := saveRecording(t.Context(), recorder, req)
	if err != nil || saved != want {
		t.Fatalf("save = %+v, %v, want %+v", saved, err, want)
	}
	retried, err := saveRecording(t.Context(), recorder, req)
	if err != nil || retried != saved {
		t.Fatalf("retry = %+v, %v, want %+v", retried, err, saved)
	}
	raw, err := os.ReadFile(vault.Vault().Path + "/" + saved.Path)
	if err != nil || !bytes.Equal(raw, req.Content) {
		t.Errorf("stored audio = %q, %v, want %q", raw, err, req.Content)
	}
}

func TestSaveRecordingAnswersAnInvalidRecordingAsAnInvalidArgument(t *testing.T) {
	req := readFixture[api.SaveRequest](t, "request")
	req.Content = nil

	got, err := saveRecording(t.Context(), save.New(func(domain.VaultID) save.Files { return nil }), req)

	apiErr, ok := errors.AsType[*server.APIError](err)
	if !ok || apiErr.Code != server.CodeInvalidArgument || got != (api.SaveResponse{}) {
		t.Fatalf("save = %+v, %v, want an invalid argument and an empty response", got, err)
	}
}

func TestMountMissingHostEnv(t *testing.T) {
	t.Setenv(hostcall.HostPortEnv, "")
	t.Setenv(hostcall.PluginTokenEnv, "")

	err := Mount(server.New())
	if !errors.Is(err, hostcall.ErrNoHost) {
		t.Fatalf("Mount() err = %v, want %v", err, hostcall.ErrNoHost)
	}
}

func TestMountRegistersSaveRecording(t *testing.T) {
	t.Setenv(hostcall.HostPortEnv, "9999")
	t.Setenv(hostcall.PluginTokenEnv, "test-token")

	handler, err := server.NewLinkedHandler(map[string]string{
		hostcall.PluginTokenEnv: "test-token",
	}, Mount)
	if err != nil {
		t.Fatalf("NewLinkedHandler() unexpected error = %v", err)
	}

	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/"+api.Service+"/"+api.SaveRecording, strings.NewReader("{}"))
	req.Header.Set("Authorization", "Bearer test-token")
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d (body: %s)", rec.Code, http.StatusBadRequest, rec.Body.String())
	}
}
