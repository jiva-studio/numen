package core

import (
	"net/http"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/command"
	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
	"github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1/numenv1connect"
)

func limitFileTextCalls(token string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// A request without the token is read no further; the handler behind refuses it.
		if r.URL.Path != numenv1connect.CommandServiceRunPluginCommandProcedure || !hasBearerToken(r, token) {
			next.ServeHTTP(w, r)
			return
		}
		serveFileTextRun(w, r, next)
	})
}

func serveFileTextRun(w http.ResponseWriter, r *http.Request, next http.Handler) {
	request := &v1.RunPluginCommandRequest{}
	if !readSmallRequest(w, r, request) {
		return
	}
	if request.GetCommand() != command.CreateText {
		http.NotFound(w, r)
		return
	}
	next.ServeHTTP(w, r)
}
