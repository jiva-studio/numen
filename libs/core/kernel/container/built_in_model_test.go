package container

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"connectrpc.com/connect"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/plugin/hostendpoint"
	vaultapi "github.com/jiva-studio/numen/libs/core/kernel/adapter/plugin/hostendpoint/vault"
	plugindomain "github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapterlib/wire/wiretest"
	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
	"github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1/numenv1connect"
)

func buildPackedModel(t *testing.T, model []byte) []byte {
	t.Helper()
	var packed bytes.Buffer
	writer := gzip.NewWriter(&packed)
	if _, err := writer.Write(model); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	return packed.Bytes()
}

type speechPluginLifecycle struct{ wiretest.PluginLifecycle }

func (speechPluginLifecycle) Shutdown(context.Context, *connect.Request[v1.ShutdownRequest]) (*connect.Response[v1.ShutdownResponse], error) {
	return connect.NewResponse(&v1.ShutdownResponse{}), nil
}

// A plugin linked into the application of the phone asks for the model of its manifest. The connection breaks in the
// middle of the download, which goes on from the byte it reached.
func TestAPluginLinkedIntoThePhoneFetchesTheModelItDeclares(t *testing.T) {
	model := []byte("weights of an example speech model")
	packed := buildPackedModel(t, model)
	var ranges []string
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ranges = append(ranges, r.Header.Get("Range"))
		if len(ranges) == 1 {
			w.Header().Set("Content-Length", fmt.Sprint(len(packed)))
			if _, err := w.Write(packed[:20]); err != nil {
				t.Error(err)
			}
			return
		}
		http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(packed))
	}))
	t.Cleanup(server.Close)
	sum := sha256.Sum256(packed)
	manifestText := fmt.Sprintf(`{"id":%q,"name":"Kite","version":"1.0.0","targets":["mobile.notes"],"backend":{"entrypoint":"bin/kite"},
		"dependencies":[{"id":"model","kind":"model","version":"1","sourceUrl":"%s/en-ru.tzf.gz","checksumSha256":%q,"sizeBytes":%d}]}`,
		kitePlugin, server.URL, hex.EncodeToString(sum[:]), len(packed))
	var given map[string]string
	management, supervision, err := OpenPluginRoles(NewResources(), PluginHostRequest{
		Target: "mobile.notes", Report: func(err error) { t.Error(err) },
		RegisterBuiltIn: func(registrar BuiltInRegistrar) error {
			return registrar.RegisterBuiltIn([]byte(manifestText), func(vars map[string]string) (http.Handler, error) {
				given = vars
				mux := http.NewServeMux()
				mux.Handle(numenv1connect.NewPluginLifecycleServiceHandler(speechPluginLifecycle{}))
				return mux, nil
			}, nil)
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := management.Teardown.TeardownAll(context.WithoutCancel(t.Context()), 0); err != nil {
			t.Error(err)
		}
	})
	execution, preferences, endpoints := CreatePluginHost(management, supervision)
	preferences.SetStorage(t.TempDir(), t.TempDir())
	endpoints.lender.Update(func(l *hostendpoint.Lent) { l.Vault = &vaultapi.Access{} })
	models := supervision.Storage.GetModelsDir()
	supervision.Dependencies.Replace(newModelsRegistry(models, server.Client()))
	if _, err := execution.Runtime.EnsureActive(t.Context(), kitePlugin, plugindomain.Holder{Who: plugindomain.WhoWindow, Why: "test"}); err != nil {
		t.Fatal(err)
	}

	request := connect.NewRequest(&v1.FetchDependencyRequest{Id: "model"})
	request.Header().Set("Authorization", "Bearer "+given["NUMEN_PLUGIN_TOKEN"])
	answer, err := numenv1connect.NewHostDependencyServiceClient(http.DefaultClient, "http://127.0.0.1:"+given["NUMEN_HOST_PORT"]).FetchDependency(t.Context(), request)

	if err != nil || answer.Msg.GetError() != v1.ErrorCode_ERROR_CODE_UNSPECIFIED {
		t.Fatalf("the model was not fetched: %v, %v", answer, err)
	}
	if path := answer.Msg.GetPath(); !strings.HasPrefix(path, models) || !strings.HasSuffix(path, "en-ru.tzf") {
		t.Errorf("the model is at %s, want it unpacked under %s", path, models)
	}
	if got, err := os.ReadFile(answer.Msg.GetPath()); err != nil || !bytes.Equal(got, model) {
		t.Errorf("the model holds %q (%v)", got, err)
	}
	if !slices.Equal(ranges, []string{"", "bytes=20-"}) {
		t.Errorf("Range headers = %q, want the second to go on from byte 20", ranges)
	}
}
