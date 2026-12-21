package service

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/cache"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/fileprovider"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/hosttest"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/internal/adapter/clock"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/internal/adapter/hoststore"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/internal/adapter/loops"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/synctest"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/wire/errorwire"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/wire/settingswire"
)

func TestFileProvider_AnswersAFailureOfTheMethodWithItsCodeAndPlainText(t *testing.T) {
	t.Parallel()
	r := newRuntime(parts{clock: clock.System{}, getDataDir: cache.GetDataDir, state: hoststore.New(nil)})
	mux := http.NewServeMux()
	mux.Handle(fileprovider.NewHandler(fileProvider{runtime: r}))
	web := httptest.NewServer(mux)
	t.Cleanup(web.Close)

	for _, method := range []string{"FetchFile", "GetDownloadProgress"} {
		request, err := http.NewRequestWithContext(
			t.Context(), http.MethodPost, web.URL+"/numen.v1.FileProviderService/"+method, strings.NewReader(`{"vaultId":"v-1","path":"a.pdf"}`),
		)
		if err != nil {
			t.Fatal(err)
		}
		request.Header.Set("Content-Type", "application/json")
		answer, err := web.Client().Do(request)
		if err != nil {
			t.Fatal(err)
		}
		var failure struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		}
		err = json.NewDecoder(answer.Body).Decode(&failure)
		if closeErr := answer.Body.Close(); closeErr != nil {
			t.Fatal(closeErr)
		}
		if err != nil {
			t.Fatal(err)
		}

		if want := string(errorwire.GetCode(errNotConfigured)); failure.Code != want {
			t.Errorf("%s failed with code %q, want %q", method, failure.Code, want)
		}
		if want := errorwire.GetText(errNotConfigured); failure.Message != want {
			t.Errorf("%s failed with %q, want %q", method, failure.Message, want)
		}
	}

	dropRequest, err := http.NewRequestWithContext(
		t.Context(), http.MethodPost, web.URL+"/numen.v1.FileProviderService/DropDownload", strings.NewReader(`{"vaultId":"v-1","path":"a.pdf"}`),
	)
	if err != nil {
		t.Fatal(err)
	}
	dropRequest.Header.Set("Content-Type", "application/json")
	dropAnswer, err := web.Client().Do(dropRequest)
	if err != nil {
		t.Fatal(err)
	}
	var dropResponse struct {
		Error  string `json:"error"`
		Detail string `json:"detail"`
	}
	err = json.NewDecoder(dropAnswer.Body).Decode(&dropResponse)
	if closeErr := dropAnswer.Body.Close(); closeErr != nil {
		t.Fatal(closeErr)
	}
	if err != nil {
		t.Fatal(err)
	}
	if dropAnswer.StatusCode != http.StatusOK || dropResponse.Error != "ERROR_CODE_UNAVAILABLE" {
		t.Errorf("DropDownload status = %d, error = %q, want 200 and ERROR_CODE_UNAVAILABLE", dropAnswer.StatusCode, dropResponse.Error)
	}
	if want := errorwire.GetText(errNotConfigured); dropResponse.Detail != want {
		t.Errorf("DropDownload detail = %q, want %q", dropResponse.Detail, want)
	}
}

func TestFileProvider_DropDownloadAnswersNotFoundForAFileTheVaultDoesNotSync(t *testing.T) {
	t.Parallel()
	vault := hosttest.CreateOnDisk(t, "notes", nil)
	r := newRuntime(parts{clock: clock.System{}, getDataDir: cache.GetDataDir, state: hoststore.New(synctest.Host{Root: vault})})
	r.session = loops.NewSupervisor(func(ctx context.Context, addresses loops.Addresses) (*Backend, map[string]func(context.Context) error) {
		backend, _ := r.start(ctx, addresses)
		return backend, nil
	})
	t.Cleanup(r.stop)
	r.configure(map[string]string{settingswire.SettingServer: "https://sync.example.test", settingswire.SettingSignInServer: "https://account.example.test"})

	err := fileProvider{runtime: r}.DropDownload(t.Context(), string(vault.Vault().ID), "Books/Guide.pdf")

	drop, ok := errors.AsType[*fileprovider.DropError](err)
	if !ok || drop.Code != fileprovider.CodeNotFound {
		t.Errorf("DropDownload() = %v, want the error code not found", err)
	}
}
