package service

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/hosttest"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/hostcall"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/server"
	"github.com/jiva-studio/numen/plugins/views-media-viewer/backend/api"
)

type stubRecordingFiles struct {
	createErr error
	readData  []byte
	readErr   error
}

func (s stubRecordingFiles) Read(_ context.Context, _ string) ([]byte, domain.FileStat, error) {
	return s.readData, domain.FileStat{}, s.readErr
}

func (s stubRecordingFiles) Create(_ context.Context, _ string, _ []byte) error {
	return s.createErr
}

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
	saved, err := saveRecording(t.Context(), vault, req)
	if err != nil || saved != want {
		t.Fatalf("save = %+v, %v, want %+v", saved, err, want)
	}
	retried, err := saveRecording(t.Context(), vault, req)
	if err != nil || retried != saved {
		t.Fatalf("retry = %+v, %v, want %+v", retried, err, saved)
	}
	raw, err := os.ReadFile(vault.Vault().Path + "/" + saved.Path)
	if err != nil || !bytes.Equal(raw, req.Content) {
		t.Errorf("stored audio = %q, %v, want %q", raw, err, req.Content)
	}
}

func TestSaveRecordingValidationErrors(t *testing.T) {
	base := readFixture[api.SaveRequest](t, "request")
	tests := []struct {
		name   string
		mutate func(*api.SaveRequest)
	}{
		{
			name:   "empty content",
			mutate: func(r *api.SaveRequest) { r.Content = nil },
		},
		{
			name:   "empty vault id",
			mutate: func(r *api.SaveRequest) { r.VaultID = "" },
		},
		{
			name:   "invalid folder",
			mutate: func(r *api.SaveRequest) { r.Folder = "../bad" },
		},
		{
			name:   "unsupported media type",
			mutate: func(r *api.SaveRequest) { r.MediaType = "audio/wav" },
		},
		{
			name:   "invalid startedAt timestamp",
			mutate: func(r *api.SaveRequest) { r.StartedAt = "not-a-time" },
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			req := base
			tc.mutate(&req)
			got, err := saveRecording(t.Context(), stubRecordingFiles{}, req)
			if err == nil {
				t.Fatalf("saveRecording() = %+v, nil; want error", got)
			}
			if got != (api.SaveResponse{}) {
				t.Errorf("saveRecording() response = %+v, want empty", got)
			}
			apiErr, ok := errors.AsType[*server.APIError](err)
			if !ok {
				t.Fatalf("error type = %T, want *server.APIError", err)
			}
			if apiErr.Code != server.CodeInvalidArgument {
				t.Errorf("error code = %q, want %q", apiErr.Code, server.CodeInvalidArgument)
			}
		})
	}
}

func TestSaveRecordingStorageErrors(t *testing.T) {
	req := readFixture[api.SaveRequest](t, "request")
	writeErr := errors.New("disk full")
	readErr := errors.New("read failed")

	tests := []struct {
		name      string
		files     stubRecordingFiles
		wantIsErr error
	}{
		{
			name:      "create failure wraps error",
			files:     stubRecordingFiles{createErr: writeErr},
			wantIsErr: writeErr,
		},
		{
			name: "already exists with different bytes returns error",
			files: stubRecordingFiles{
				createErr: host.ErrAlreadyExists,
				readData:  []byte("other-audio"),
			},
			wantIsErr: host.ErrAlreadyExists,
		},
		{
			name: "already exists with read error returns error even when bytes match",
			files: stubRecordingFiles{
				createErr: host.ErrAlreadyExists,
				readData:  req.Content,
				readErr:   readErr,
			},
			wantIsErr: host.ErrAlreadyExists,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := saveRecording(t.Context(), tc.files, req)
			if !errors.Is(err, tc.wantIsErr) {
				t.Fatalf("saveRecording() err = %v, want %v", err, tc.wantIsErr)
			}
			if got != (api.SaveResponse{}) {
				t.Errorf("saveRecording() response = %+v, want empty", got)
			}
		})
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
