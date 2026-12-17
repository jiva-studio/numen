package core

import (
	"bytes"
	"errors"
	"io"
	"mime"
	"net/http"
	"os"
	"path/filepath"

	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
	"github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1/numenv1connect"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
)

// vaultsFolder is the folder under the folder of the core that holds every vault the person makes on the phone. The
// first vault of the phone stays in the folder "vault" beside it.
const vaultsFolder = "vaults"

// maxVaultRequestBytes is the largest request to add or open a vault that the phone reads: a path and a name.
const maxVaultRequestBytes = 64 << 10

// limitVaultCalls keeps the vaults of the phone in vaultsDir. A vault is added or opened from a synced vault only
// in a folder directly in vaultsDir, and the folder of a vault that is added is made first; the phone has no
// folder picker. The phone renames and removes no vault, so those calls are refused.
func limitVaultCalls(vaultsDir string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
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
	body, err := io.ReadAll(io.LimitReader(r.Body, maxVaultRequestBytes+1))
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if len(body) > maxVaultRequestBytes {
		http.Error(w, "the request is too large", http.StatusRequestEntityTooLarge)
		return
	}
	if err := readRequest(r.Header.Get("Content-Type"), body, request); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	folder := filepath.Clean(request.GetPath())
	if !filepath.IsAbs(folder) || filepath.Dir(folder) != vaultsDir {
		http.Error(w, "a vault of the phone is a folder in "+vaultsDir, http.StatusForbidden)
		return
	}
	if isFolderMade {
		if err := os.Mkdir(folder, 0o755); err != nil && !errors.Is(err, os.ErrExist) {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
	}
	r.Body = io.NopCloser(bytes.NewReader(body))
	r.ContentLength = int64(len(body))
	next.ServeHTTP(w, r)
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
