package service

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/clock/clocktest"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/server"
	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/api"
	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/internal/adapter/records"
	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/internal/testsupport"
	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/ports"
	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/usecase/archive"
)

func createRetentionHandler(t *testing.T) http.Handler {
	t.Helper()
	folders := map[string]*testsupport.Folder{"writing": testsupport.NewFolder(), "notes": testsupport.NewFolder()}
	vaults := archive.NewVaults(func(id string) ports.Records { return records.New(folders[id]) }, &clocktest.Fake{})
	t.Cleanup(func() {
		if err := vaults.Close(); err != nil {
			t.Error(err)
		}
	})
	h := &histories{vaults: vaults, registry: testsupport.NewVaultList("writing", "notes")}
	handler, err := server.NewLinkedHandler(map[string]string{"NUMEN_PLUGIN_TOKEN": "api-token"}, func(s *server.Server) error {
		methods := s.NewAPI(api.Service)
		server.Handle(methods, api.MethodGetRetention, h.getRetention)
		server.Handle(methods, api.MethodPreviewRetention, h.getRetentionPreview)
		server.Handle(methods, api.MethodConfirmRetention, h.confirmRetention)
		server.Handle(methods, api.MethodRefreshRetention, h.refreshRetention)
		return methods.Err()
	})
	if err != nil {
		t.Fatal(err)
	}
	return handler
}

func callRetention[Res any](t *testing.T, handler http.Handler, vault, method, request string) (int, Res) {
	t.Helper()
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/"+api.Service+"/"+method, strings.NewReader(request))
	req.Header.Set("Authorization", "Bearer api-token")
	if vault != "" {
		req.Header.Set("Numen-Vault", vault)
	}
	recorded := httptest.NewRecorder()
	handler.ServeHTTP(recorded, req)
	var got Res
	if err := json.Unmarshal(recorded.Body.Bytes(), &got); err != nil {
		t.Fatalf("%s: %q, %v", method, recorded.Body, err)
	}
	return recorded.Code, got
}

func TestAPeriodIsConfirmedForTheVaultOfTheWindow(t *testing.T) {
	handler := createRetentionHandler(t)
	_, previous := callRetention[api.PreviewRetentionResponse](t, handler, "writing", api.MethodPreviewRetention, `{"unit":"days","count":1}`)
	_, preview := callRetention[api.PreviewRetentionResponse](t, handler, "writing", api.MethodPreviewRetention, `{"unit":"months","count":6}`)
	if preview.Token == "" || preview.AffectedCount != 0 {
		t.Fatalf("preview: %+v", preview)
	}
	for name, sent := range map[string]struct{ vault, token string }{
		"the previous preview": {vault: "writing", token: previous.Token},
		"another vault":        {vault: "notes", token: preview.Token},
	} {
		code, refused := callRetention[server.APIError](t, handler, sent.vault, api.MethodConfirmRetention, `{"token":"`+sent.token+`"}`)
		if code != http.StatusPreconditionFailed || refused.Message != "error.chatChanged" {
			t.Errorf("%s: %d, %+v", name, code, refused)
		}
	}
	want := api.RetentionSetting{Unit: "months", Count: 6}
	if _, got := callRetention[api.RetentionSetting](t, handler, "writing", api.MethodConfirmRetention, `{"token":"`+preview.Token+`"}`); got != want {
		t.Fatalf("confirmed setting: %+v", got)
	}
	for vault, want := range map[string]api.RetentionSetting{"writing": want, "notes": {Unit: "forever", Count: 0}} {
		if _, got := callRetention[api.RetentionSetting](t, handler, vault, api.MethodGetRetention, `{}`); got != want {
			t.Errorf("setting of %s: %+v, want %+v", vault, got, want)
		}
	}
}

func TestAPeriodNeedsAVaultAndAKnownUnit(t *testing.T) {
	handler := createRetentionHandler(t)
	for method, request := range map[string]string{
		api.MethodGetRetention: `{}`, api.MethodPreviewRetention: `{"unit":"days","count":1}`, api.MethodConfirmRetention: `{"token":"preview"}`,
	} {
		if code, refused := callRetention[server.APIError](t, handler, "", method, request); code != http.StatusPreconditionFailed {
			t.Errorf("%s without a vault: %d, %+v", method, code, refused)
		}
	}
	for _, request := range []string{`{}`, `{"unit":"weeks","count":1}`, `{"unit":"days","count":0}`} {
		if code, refused := callRetention[server.APIError](t, handler, "writing", api.MethodPreviewRetention, request); code != http.StatusBadRequest {
			t.Errorf("preview of %s: %d, %+v", request, code, refused)
		}
	}
	if code, _ := callRetention[struct{}](t, handler, "", api.MethodRefreshRetention, `{}`); code != http.StatusOK {
		t.Errorf("refresh: %d", code)
	}
}
