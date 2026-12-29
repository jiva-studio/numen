package core

import (
	"net/http"

	historydomain "github.com/jiva-studio/numen/libs/core/kernel/domain/history"
	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
	"github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1/numenv1connect"
	chatapi "github.com/jiva-studio/numen/plugins/agents-chat-history/backend/api"
)

func limitPluginDataCalls(token string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != numenv1connect.PluginDataServiceDeletePluginDataProcedure || !hasBearerToken(r, token) {
			next.ServeHTTP(w, r)
			return
		}
		request := &v1.DeletePluginDataRequest{}
		if !readSmallRequest(w, r, request) {
			return
		}
		if id := request.GetPluginId(); id != chatapi.Service && id != historydomain.DataID {
			http.NotFound(w, r)
			return
		}
		if len(r.Header.Values("Numen-Vault")) != 1 || r.Header.Get("Numen-Vault") == "" {
			http.Error(w, "the confirmed vault is required", http.StatusPreconditionFailed)
			return
		}
		next.ServeHTTP(w, r)
	})
}
