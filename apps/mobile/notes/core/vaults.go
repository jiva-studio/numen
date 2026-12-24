package core

import (
	"bytes"
	"crypto/subtle"
	"errors"
	"io"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/plugin/hostendpoint/vault"
	"github.com/jiva-studio/numen/libs/shared/pathscope"
	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
	"github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1/numenv1connect"
	chatapi "github.com/jiva-studio/numen/plugins/agents-chat-history/backend/api"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
)

// vaultsFolder is the folder under the folder of the core that holds every vault the person makes on the phone. The
// first vault of the phone stays in the folder "vault" beside it.
const vaultsFolder = "vaults"

// maxSmallRequestBytes is the largest request the phone reads before it passes it on: to add or open a vault, a path
// and a name; to run a command, a plugin, a command and a path.
const maxSmallRequestBytes = 64 << 10

func limitVaultCalls(vaultsDir, token string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// A request without the token touches no folder; the handler behind refuses it.
		if !hasBearerToken(r, token) {
			next.ServeHTTP(w, r)
			return
		}
		// The window supplies its current vault for every chat history call.
		if strings.HasPrefix(r.URL.Path, "/"+chatapi.Service+"/") {
			r.Header.Del(vault.Header)
		}
		switch r.URL.Path {
		case numenv1connect.VaultsServiceRenameVaultProcedure, numenv1connect.VaultsServiceRemoveVaultProcedure:
			http.NotFound(w, r)
			return
		case numenv1connect.VaultsServiceAddVaultProcedure:
			serveInVaultsFolder(w, r, vaultsDir, true, &v1.AddVaultRequest{}, next)
			return
		case numenv1connect.RemoteVaultServiceOpenRemoteVaultProcedure:
			serveInVaultsFolder(w, r, vaultsDir, false, &v1.OpenRemoteVaultRequest{}, next)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// pathRequest is a request that names the folder of a vault.
type pathRequest interface {
	proto.Message
	GetPath() string
}

func serveInVaultsFolder(w http.ResponseWriter, r *http.Request, vaultsDir string, isFolderMade bool, request pathRequest, next http.Handler) {
	if !readSmallRequest(w, r, request) {
		return
	}
	asked := filepath.Clean(request.GetPath())
	name := filepath.Base(asked)
	if !filepath.IsAbs(asked) || filepath.Dir(asked) != vaultsDir || !pathscope.IsBaseName(name) {
		http.Error(w, "a vault of the phone is a folder in "+vaultsDir, http.StatusForbidden)
		return
	}
	if isFolderMade {
		if err := makeVaultFolder(vaultsDir, name); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
	}
	next.ServeHTTP(w, r)
}

func readSmallRequest(w http.ResponseWriter, r *http.Request, message proto.Message) bool {
	// gomutants:disable-next-line INTEGER_INCREMENT reason="a read limit of two bytes over the largest request reads a body the size check below refuses just the same"
	body, err := io.ReadAll(io.LimitReader(r.Body, maxSmallRequestBytes+1))
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return false
	}
	if len(body) > maxSmallRequestBytes {
		http.Error(w, "the request is too large", http.StatusRequestEntityTooLarge)
		return false
	}
	if err := readRequest(r.Header.Get("Content-Type"), body, message); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return false
	}
	r.Body = io.NopCloser(bytes.NewReader(body))
	r.ContentLength = int64(len(body))
	return true
}

func readRequest(contentType string, body []byte, request proto.Message) error {
	mediaType, _, err := mime.ParseMediaType(contentType)
	if err != nil {
		return err
	}
	if mediaType == "application/proto" {
		return proto.Unmarshal(body, request)
	}
	return protojson.UnmarshalOptions{DiscardUnknown: true}.Unmarshal(body, request)
}

func makeVaultFolder(vaultsDir, name string) error {
	root, err := os.OpenRoot(vaultsDir)
	if err != nil {
		return err
	}
	err = root.Mkdir(name, 0o755)
	if errors.Is(err, os.ErrExist) {
		err = nil
	}
	return errors.Join(err, root.Close())
}

func hasBearerToken(r *http.Request, token string) bool {
	given, found := strings.CutPrefix(strings.TrimSpace(r.Header.Get("Authorization")), "Bearer ")
	return found && token != "" && subtle.ConstantTimeCompare([]byte(given), []byte(token)) == 1
}
