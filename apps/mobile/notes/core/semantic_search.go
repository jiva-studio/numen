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

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/server"
	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
	"github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1/numenv1connect"
	embeddings "github.com/jiva-studio/numen/plugins/engines-embeddings"
	embeddingsservice "github.com/jiva-studio/numen/plugins/engines-embeddings/backend/service"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
)

// searchSettingKeys are the settings of the search plugin the window of the phone writes: whether semantic search is
// on, and the connection it embeds through.
var searchSettingKeys = []string{"enabled", "source", "connections"}

// maxSettingsRequestBytes is the largest request to write settings that the phone reads: three settings of one
// plugin.
const maxSettingsRequestBytes = 64 << 10

// searchPlugin is the plugin of semantic search built into the phone: the plugin of the computer, off until the
// person turns semantic search on, since the phone has no local model to embed with.
type searchPlugin struct {
	id       string
	manifest []byte
}

func readSearchPlugin() (searchPlugin, error) {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(embeddings.Manifest, &fields); err != nil {
		return searchPlugin{}, err
	}
	var id string
	if err := json.Unmarshal(fields["id"], &id); err != nil {
		return searchPlugin{}, err
	}
	fields["isOffByDefault"] = json.RawMessage("true")
	manifest, err := json.Marshal(fields)
	if err != nil {
		return searchPlugin{}, err
	}
	return searchPlugin{id: id, manifest: manifest}, nil
}

func serveSearchPlugin(vars map[string]string) (http.Handler, error) {
	return server.NewLinkedHandler(vars, embeddingsservice.Mount)
}

// limitSettingsCalls serves the window of the phone the settings of the search plugin pluginID alone, and lets it
// write only those of semantic search. The settings file holds what other plugins keep, which no caller of the phone
// reads out.
func limitSettingsCalls(pluginID, token string, next http.Handler) http.Handler {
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
				narrowed, err := narrowSettingsJSON(answer.GetSettingsJson(), pluginID)
				answer.SettingsJson, answer.Path, answer.App, answer.AppGroups = narrowed, "", nil, nil
				answer.Plugins = slices.DeleteFunc(answer.Plugins, func(one *v1.PluginInfo) bool { return one.GetId() != pluginID })
				return err
			})
		case numenv1connect.SettingsServiceWriteSettingsProcedure:
			if !isSearchSettingsWrite(w, r, pluginID) {
				return
			}
			serveNarrowed(w, r, next, &v1.WriteSettingsResponse{}, func(answer *v1.WriteSettingsResponse) error {
				narrowed, err := narrowSettingsJSON(answer.GetSettingsJson(), pluginID)
				answer.SettingsJson = narrowed
				return err
			})
		default:
			http.NotFound(w, r)
		}
	})
}

// isSearchSettingsWrite reads the request to write settings and leaves it to be read again. It answers the request
// and returns false when it writes anything other than the settings of semantic search.
func isSearchSettingsWrite(w http.ResponseWriter, r *http.Request, pluginID string) bool {
	body, err := io.ReadAll(io.LimitReader(r.Body, maxSettingsRequestBytes+1))
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return false
	}
	if len(body) > maxSettingsRequestBytes {
		http.Error(w, "the request is too large", http.StatusRequestEntityTooLarge)
		return false
	}
	request := &v1.WriteSettingsRequest{}
	if err := readRequest(r.Header.Get("Content-Type"), body, request); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return false
	}
	if len(request.GetSettings()) == 0 {
		http.Error(w, "the request names no setting", http.StatusBadRequest)
		return false
	}
	for _, setting := range request.GetSettings() {
		path := setting.GetKeyPath()
		if len(path) != 2 || path[0] != pluginID || !slices.Contains(searchSettingKeys, path[1]) {
			http.Error(w, "the phone writes only the settings of semantic search", http.StatusForbidden)
			return false
		}
	}
	r.Body = io.NopCloser(bytes.NewReader(body))
	r.ContentLength = int64(len(body))
	return true
}

// serveNarrowed serves the request with next and writes its answer, once narrow has cut it down. A failure of next
// is written as it is.
func serveNarrowed[T proto.Message](w http.ResponseWriter, r *http.Request, next http.Handler, answer T, narrow func(T) error) {
	// The answer is read here, so it comes back uncompressed.
	r.Header.Del("Accept-Encoding")
	r.Header.Del("Connect-Accept-Encoding")
	held := &heldResponse{header: http.Header{}, status: http.StatusOK}
	next.ServeHTTP(held, r)
	contentType := held.header.Get("Content-Type")
	body := held.body.Bytes()
	if held.status == http.StatusOK {
		narrowed, err := narrowAnswer(contentType, body, answer, narrow)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		body = narrowed
	}
	copyHeader(w.Header(), held.header)
	w.Header().Set("Content-Length", strconv.Itoa(len(body)))
	w.WriteHeader(held.status)
	if _, err := w.Write(body); err != nil {
		return
	}
}

func narrowAnswer[T proto.Message](contentType string, body []byte, answer T, narrow func(T) error) ([]byte, error) {
	mediaType, _, err := mime.ParseMediaType(contentType)
	if err != nil {
		return nil, err
	}
	isBinary := mediaType == "application/proto"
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

// narrowSettingsJSON returns the settings of the plugin pluginID alone, under its id.
func narrowSettingsJSON(settingsJSON, pluginID string) (string, error) {
	var owners map[string]json.RawMessage
	if err := json.Unmarshal([]byte(settingsJSON), &owners); err != nil {
		return "", err
	}
	kept := map[string]json.RawMessage{}
	if own, isSet := owners[pluginID]; isSet {
		kept[pluginID] = own
	}
	narrowed, err := json.Marshal(kept)
	return string(narrowed), err
}

func copyHeader(to, from http.Header) {
	for name, values := range from {
		to[name] = slices.Clone(values)
	}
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
