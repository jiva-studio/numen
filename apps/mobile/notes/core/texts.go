package core

import (
	"net/http"
	"strings"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/command"
	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
	"github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1/numenv1connect"
)

// limitFileTextCalls serves of the commands only the runs of the handlers of the shared command that creates the text
// of a file, and of the texts only the reading of the live text of a file.
func limitFileTextCalls(token string, next http.Handler) http.Handler {
	commands := "/" + numenv1connect.CommandServiceName + "/"
	texts := "/" + numenv1connect.TextServiceName + "/"
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// A request without the token is read no further; the handler behind refuses it.
		if !hasBearerToken(r, token) {
			next.ServeHTTP(w, r)
			return
		}
		switch {
		case r.URL.Path == numenv1connect.CommandServiceRunPluginCommandProcedure:
			serveFileTextRun(w, r, next)
		case strings.HasPrefix(r.URL.Path, commands),
			strings.HasPrefix(r.URL.Path, texts) && r.URL.Path != numenv1connect.TextServiceReadLiveTextProcedure:
			http.NotFound(w, r)
		default:
			next.ServeHTTP(w, r)
		}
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
