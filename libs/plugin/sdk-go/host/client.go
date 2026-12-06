package host

import (
	"net/http"

	"connectrpc.com/connect"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/hostcall"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/internal/transport"
	"github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1/numenv1connect"
)

// Host is the clients of the host services a plugin calls about a vault: the vaults and their index, the
// files, the notes, the links, the plugin's cache and the window. Each client calls the vault the window
// shows, or the vault With names.
type Host struct {
	Vaults *VaultClient
	Files  *FileClient
	Notes  *NoteClient
	Links  *LinkClient
	Cache  *CacheClient
	Window *WindowClient
}

// vaultHeader names the vault a call works.
const vaultHeader = "Numen-Vault"

// GetRequestVault is the vault a request a window forwards to the plugin works, as its Numen-Vault
// header names it, and empty where the request names none.
func GetRequestVault(header http.Header) domain.VaultID {
	return domain.VaultID(header.Get(vaultHeader))
}

func request[T any](vault string, msg *T) *connect.Request[T] {
	req := connect.NewRequest(msg)
	if vault != "" {
		req.Header().Set(vaultHeader, vault)
	}
	return req
}

// NewHostFromEnv connects to the host the process was started for: its endpoint and the token identifying
// the plugin come from the environment. It returns hostcall.ErrNoHost where the environment names no host.
func NewHostFromEnv() (*Host, error) {
	addr, err := hostcall.ReadEnv()
	if err != nil {
		return nil, err
	}
	return NewHost(addr), nil
}

// NewHost returns the clients of the host at the endpoint.
func NewHost(endpoint hostcall.Endpoint) *Host {
	httpClient := transport.GetHTTPClient()
	options := transport.BuildOptions(endpoint)
	vaults := numenv1connect.NewHostVaultServiceClient(httpClient, endpoint.BaseURL, options...)
	files := numenv1connect.NewHostFileServiceClient(httpClient, endpoint.BaseURL, options...)
	return &Host{
		Vaults: &VaultClient{
			vaults: vaults,
			list:   numenv1connect.NewVaultsServiceClient(httpClient, endpoint.BaseURL, options...),
		},
		Files:  &FileClient{files: files, vaults: vaults},
		Notes:  &NoteClient{notes: numenv1connect.NewHostNoteServiceClient(httpClient, endpoint.BaseURL, options...)},
		Links:  &LinkClient{links: numenv1connect.NewHostLinkServiceClient(httpClient, endpoint.BaseURL, options...)},
		Cache:  &CacheClient{cache: numenv1connect.NewHostCacheServiceClient(httpClient, endpoint.BaseURL, options...)},
		Window: &WindowClient{window: numenv1connect.NewHostWindowServiceClient(httpClient, endpoint.BaseURL, options...)},
	}
}

// With returns the clients for the vault with the given identity, used as the shown vault is. A call on
// them returns ErrUnknownVault when the installation has no such vault.
func (h *Host) With(id domain.VaultID) *Host {
	return &Host{
		Vaults: h.Vaults.With(id), Files: h.Files.With(id), Notes: h.Notes.With(id),
		Links: h.Links.With(id), Cache: h.Cache.With(id), Window: h.Window.With(id),
	}
}
