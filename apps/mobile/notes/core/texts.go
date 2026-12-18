package core

import (
	"bytes"
	"io"
	"mime"
	"net/http"
	"strings"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/command"
	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
	"github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1/numenv1connect"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
)

func limitFileTextCalls(token, pluginID string, next http.Handler) http.Handler {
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
			serveFileTextRun(w, r, pluginID, next)
		case strings.HasPrefix(r.URL.Path, commands),
			strings.HasPrefix(r.URL.Path, texts) && r.URL.Path != numenv1connect.TextServiceReadLiveTextProcedure:
			http.NotFound(w, r)
		default:
			next.ServeHTTP(w, r)
		}
	})
}

func serveFileTextRun(w http.ResponseWriter, r *http.Request, pluginID string, next http.Handler) {
	request := &v1.RunPluginCommandRequest{}
	if !readSmallRequest(w, r, request) {
		return
	}
	if request.GetCommand() != command.CreateText {
		http.NotFound(w, r)
		return
	}
	if request.GetPluginId() == "" {
		request.PluginId = pluginID
		if !writeFileTextRequest(w, r, request) {
			return
		}
	}
	next.ServeHTTP(w, r)
}

func writeFileTextRequest(w http.ResponseWriter, r *http.Request, request *v1.RunPluginCommandRequest) bool {
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return false
	}
	marshal := protojson.Marshal
	if mediaType == "application/proto" {
		marshal = proto.Marshal
	}
	body, err := marshal(request)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return false
	}
	r.Body = io.NopCloser(bytes.NewReader(body))
	r.ContentLength = int64(len(body))
	return true
}
