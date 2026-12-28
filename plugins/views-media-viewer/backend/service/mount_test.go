package service

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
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

type createdFile struct {
	path    string
	content []byte
}

func (*createdFile) Read(context.Context, string) ([]byte, domain.FileStat, error) {
	return nil, domain.FileStat{}, errors.New("unexpected read")
}

func (f *createdFile) Create(_ context.Context, path string, content []byte) error {
	f.path, f.content = path, content
	return nil
}

func TestSaveRecordingCreatesTheRecordingOfTheRequest(t *testing.T) {
	req := readFixture[api.SaveRequest](t, "request")
	want := readFixture[api.SaveResponse](t, "response")
	file := &createdFile{}
	var vault domain.VaultID

	saved, err := saveRecording(t.Context(), save.New(func(id domain.VaultID) save.Files {
		vault = id
		return file
	}), req)

	if err != nil || saved != want {
		t.Fatalf("save = %+v, %v, want %+v", saved, err, want)
	}
	if string(vault) != req.VaultID || file.path != want.Path || !bytes.Equal(file.content, req.Content) {
		t.Errorf("created %+v in the vault %q, want %q at %q in %q", file, vault, req.Content, want.Path, req.VaultID)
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

type refusingFiles struct {
	createdFile
	err error
}

func (f *refusingFiles) Create(context.Context, string, []byte) error { return f.err }

func TestSaveRecordingAnswersTheReasonOfAFailedSave(t *testing.T) {
	req := readFixture[api.SaveRequest](t, "request")
	path := readFixture[api.SaveResponse](t, "response").Path
	tests := map[string]struct {
		failure error
		want    server.APIError
	}{
		"a read-only vault":  {host.ErrReadOnly, server.APIError{Code: server.CodeFailedPrecondition, Message: "error.readOnly", Params: nil}},
		"a vault not listed": {host.ErrUnknownVault, server.APIError{Code: server.CodeNotFound, Message: "error.unknownVault", Params: nil}},
		"another failure": {errors.New("disk full"), server.APIError{
			Code: server.CodeInternal, Message: "error.notSaved", Params: map[string]string{"reason": "create " + path + ": disk full"},
		}},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			files := &refusingFiles{createdFile: createdFile{path: "", content: nil}, err: test.failure}

			_, err := saveRecording(t.Context(), save.New(func(domain.VaultID) save.Files { return files }), req)

			got, ok := errors.AsType[*server.APIError](err)
			if !ok || !reflect.DeepEqual(*got, test.want) {
				t.Errorf("save = %v, want %+v", err, test.want)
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
