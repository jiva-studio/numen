package core

import (
	"bytes"
	"encoding/json"
	"io"
	"mime"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/jiva-studio/numen/libs/core/kernel/container"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/server"
	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
	"github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1/numenv1connect"
	embeddingsservice "github.com/jiva-studio/numen/plugins/engines-embeddings/backend/service"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
)

// maxSettingsRequestBytes is the largest request to write settings that the phone reads: three settings of one
// plugin.
const maxSettingsRequestBytes = 64 << 10

const (
	settingsJSONType  = "application/json"
	settingsProtoType = "application/proto"
)

func readPluginID(manifest []byte) (string, error) {
	var fields struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(manifest, &fields); err != nil {
		return "", err
	}
	return fields.ID, nil
}

type defaultOffRegistrar struct {
	inner container.BuiltInRegistrar
}

// RegisterBuiltIn registers a linked plugin that starts disabled on a fresh phone.
func (r defaultOffRegistrar) RegisterBuiltIn(manifest []byte, serve func(map[string]string) (http.Handler, error)) error {
	return r.inner.RegisterBuiltIn(setOffByDefault(manifest), serve)
}

func setOffByDefault(manifest []byte) []byte {
	// The phone has no local model to embed with, so semantic search stays off until the person turns it on. A
	// manifest that is not an object stays one the registration refuses.
	start := bytes.IndexByte(manifest, '{')
	return slices.Concat(manifest[:start+1], []byte(`"isOffByDefault":true,`), manifest[start+1:])
}

func serveSearchPlugin(vars map[string]string) (http.Handler, error) {
	return server.NewLinkedHandler(vars, embeddingsservice.Mount)
}

func limitSettingsCalls(pluginID, token string, next http.Handler) http.Handler {
	// The settings file holds what other plugins keep, which no caller of the phone reads out: the window gets the
	// settings of the search plugin alone and writes only those of semantic search.
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.URL.Path, "/"+numenv1connect.SettingsServiceName+"/") {
			next.ServeHTTP(w, r)
			return
		}
		// A request without the token reads and writes nothing; the handler behind refuses it.
		if !hasBearerToken(r, token) {
			next.ServeHTTP(w, r)
			return
		}
		switch r.URL.Path {
		case numenv1connect.SettingsServiceGetSettingsProcedure:
			serveNarrowed(w, r, next, &v1.GetSettingsResponse{}, func(answer *v1.GetSettingsResponse) error {
				narrowed, err := getOwnSettings(answer.GetSettingsJson(), pluginID)
				answer.SettingsJson, answer.Path, answer.App, answer.AppGroups = narrowed, "", nil, nil
				answer.Plugins = slices.DeleteFunc(answer.GetPlugins(), func(one *v1.PluginInfo) bool { return one.GetId() != pluginID })
				return err
			})
		case numenv1connect.SettingsServiceWriteSettingsProcedure:
			if !isSearchSettingsWrite(w, r, pluginID) {
				return
			}
			serveNarrowed(w, r, next, &v1.WriteSettingsResponse{}, func(answer *v1.WriteSettingsResponse) error {
				narrowed, err := getOwnSettings(answer.GetSettingsJson(), pluginID)
				answer.SettingsJson = narrowed
				return err
			})
		default:
			http.NotFound(w, r)
		}
	})
}

func isSearchSettingsWrite(w http.ResponseWriter, r *http.Request, pluginID string) bool {
	// gomutants:disable-next-line INTEGER_INCREMENT reason="a read limit of two bytes over the largest request reads a body the size check below refuses just the same"
	body, err := io.ReadAll(io.LimitReader(r.Body, maxSettingsRequestBytes+1))
	if err != nil {
		http.Error(w, "the request could not be read", http.StatusBadRequest)
		return false
	}
	if len(body) > maxSettingsRequestBytes {
		http.Error(w, "the request is too large", http.StatusRequestEntityTooLarge)
		return false
	}
	request := &v1.WriteSettingsRequest{}
	if err := readRequest(r.Header.Get("Content-Type"), body, request); err != nil {
		http.Error(w, "the settings request is invalid", http.StatusBadRequest)
		return false
	}
	if len(request.GetSettings()) == 0 {
		http.Error(w, "the request names no setting", http.StatusBadRequest)
		return false
	}
	for _, setting := range request.GetSettings() {
		path := setting.GetKeyPath()
		if len(path) != 2 || path[0] != pluginID || !isSearchSettingKey(path[1]) {
			http.Error(w, "the phone writes only the settings of semantic search", http.StatusForbidden)
			return false
		}
	}
	r.Body = io.NopCloser(bytes.NewReader(body))
	r.ContentLength = int64(len(body))
	return true
}

func serveNarrowed[T proto.Message](w http.ResponseWriter, r *http.Request, next http.Handler, answer T, narrow func(T) error) {
	// The answer is read here, so next must not compress it.
	r.Header.Del("Accept-Encoding")
	r.Header.Del("Connect-Accept-Encoding")
	held := &heldResponse{header: http.Header{}, status: http.StatusOK}
	next.ServeHTTP(held, r)
	mediaType, _, err := mime.ParseMediaType(held.header.Get("Content-Type"))
	if err != nil || !isSettingsResponseType(mediaType, held.status) {
		http.Error(w, "the settings response has an unsupported format", http.StatusBadGateway)
		return
	}
	body := held.body.Bytes()
	if held.status == http.StatusOK {
		body, err = rewriteAnswer(mediaType == settingsProtoType, body, answer, narrow)
		if err != nil {
			http.Error(w, "the settings response could not be read", http.StatusBadGateway)
			return
		}
	}
	if mediaType == settingsJSONType {
		encoded, err := json.Marshal(json.RawMessage(body))
		if err != nil {
			http.Error(w, "the settings response is invalid", http.StatusBadGateway)
			return
		}
		body = encoded
	}
	if mediaType == settingsProtoType {
		w.Header().Set("Content-Type", settingsProtoType)
	} else {
		w.Header().Set("Content-Type", settingsJSONType)
	}
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Length", strconv.Itoa(len(body)))
	w.WriteHeader(held.status)
	// gomutants:disable-next-line BRANCH_IF,CONDITIONALS_NEGATION reason="the branch returns where the function ends, so skipping it or inverting its condition ends the function at the same point"
	if _, err := w.Write(body); err != nil {
		return
	}
}

func isSettingsResponseType(mediaType string, status int) bool {
	return mediaType == settingsJSONType || status == http.StatusOK && mediaType == settingsProtoType
}

func rewriteAnswer[T proto.Message](isBinary bool, body []byte, answer T, narrow func(T) error) ([]byte, error) {
	var err error
	if isBinary {
		err = proto.Unmarshal(body, answer)
	} else {
		err = protojson.Unmarshal(body, answer)
	}
	if err != nil {
		return nil, err
	}
	if err := narrow(answer); err != nil {
		return nil, err
	}
	if isBinary {
		return proto.Marshal(answer)
	}
	return protojson.Marshal(answer)
}

func getOwnSettings(settingsJSON, pluginID string) (string, error) {
	var owners map[string]json.RawMessage
	if err := json.Unmarshal([]byte(settingsJSON), &owners); err != nil {
		return "", err
	}
	kept := map[string]json.RawMessage{}
	if own, isSet := owners[pluginID]; isSet {
		kept[pluginID] = own
	}
	narrowed, err := json.Marshal(kept)
	// gomutants:disable-next-line RETURN_ERROR_NIL reason="the map holds only values json.Unmarshal has just read, so Marshal of it never fails"
	return string(narrowed), err
}

// heldResponse keeps an answer to be read before it is written.
type heldResponse struct {
	header http.Header
	status int
	body   bytes.Buffer
}

func (h *heldResponse) Header() http.Header { return h.header }

func (h *heldResponse) WriteHeader(status int) { h.status = status }

func (h *heldResponse) Write(data []byte) (int, error) { return h.body.Write(data) }

func isSearchSettingKey(key string) bool {
	// The window writes whether semantic search is on and the connection it embeds through.
	return key == "enabled" || key == "source" || key == "connections"
}
