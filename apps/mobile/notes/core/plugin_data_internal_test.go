package core

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1/numenv1connect"
)

func TestPluginDataFilterLimitsThePhoneToHistory(t *testing.T) {
	const (
		history = `{"pluginId":"md.numen.agents.chat.history"}`
		other   = `{"pluginId":"org.example.other"}`
	)
	for _, tc := range []struct {
		body   string
		status int
		calls  int
	}{
		{other, http.StatusNotFound, 0},
		{history, http.StatusOK, 1},
		{`{}`, http.StatusNotFound, 0},
		{`{`, http.StatusBadRequest, 0},
	} {
		request := newFilterRequest(t, numenv1connect.PluginDataServiceDeletePluginDataProcedure, "application/json", strings.NewReader(tc.body), true)
		request.Header.Set("Numen-Vault", "v1")
		core := &coreBehindFilter{t: t}
		answer := httptest.NewRecorder()
		limitPluginDataCalls(filterToken, core).ServeHTTP(answer, request)
		if answer.Code != tc.status || core.calls != tc.calls {
			t.Errorf("DeletePluginData %s answered %d after %d calls", tc.body, answer.Code, core.calls)
		}
	}
}

func TestPluginDataDeletionRequiresOneConfirmedVault(t *testing.T) {
	for _, values := range [][]string{nil, {""}, {"v1", "v2"}} {
		request := newFilterRequest(t, numenv1connect.PluginDataServiceDeletePluginDataProcedure,
			"application/json", strings.NewReader(`{"pluginId":"md.numen.agents.chat.history"}`), true)
		for _, value := range values {
			request.Header.Add("Numen-Vault", value)
		}
		core := &coreBehindFilter{t: t}
		answer := httptest.NewRecorder()
		limitPluginDataCalls(filterToken, core).ServeHTTP(answer, request)
		if answer.Code != http.StatusPreconditionFailed || core.calls != 0 {
			t.Errorf("vaults %v answered %d after %d calls", values, answer.Code, core.calls)
		}
	}
}
