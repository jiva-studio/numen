package core

import (
	"net/http"

	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
	"github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1/numenv1connect"
	chatapi "github.com/jiva-studio/numen/plugins/agents-chat-history/backend/api"
	"google.golang.org/protobuf/proto"
)

type pluginDataRequest interface {
	proto.Message
	GetPluginId() string
}

func limitPluginDataCalls(token string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !hasBearerToken(r, token) {
			next.ServeHTTP(w, r)
			return
		}
		var request pluginDataRequest
		switch r.URL.Path {
		case numenv1connect.PluginDataServiceGetPluginDataProcedure:
			request = &v1.GetPluginDataRequest{}
		case numenv1connect.PluginDataServiceDeletePluginDataProcedure:
			request = &v1.DeletePluginDataRequest{}
		default:
			next.ServeHTTP(w, r)
			return
		}
		if !readSmallRequest(w, r, request) {
			return
		}
		if request.GetPluginId() != chatapi.Service {
			http.NotFound(w, r)
			return
		}
		if r.URL.Path == numenv1connect.PluginDataServiceDeletePluginDataProcedure {
			if len(r.Header.Values("Numen-Vault")) != 1 || r.Header.Get("Numen-Vault") == "" {
				http.Error(w, "the confirmed vault is required", http.StatusPreconditionFailed)
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}
