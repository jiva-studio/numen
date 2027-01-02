package hostendpoint

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"connectrpc.com/connect"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/plugin/hostendpoint/vault"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/chunking"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/transport"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/pluginindex"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
	"github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1/numenv1connect"
)

type collectionManifests struct {
	Manifests
}

func (collectionManifests) IsCollectionProvider(pluginID string) bool {
	return pluginID == "md.numen.a"
}

func TestCollectionServiceRequiresAnAvailableVaultAndCollectionIndex(t *testing.T) {
	host := newCallers()
	host.vault = vaultOf(newMemoryVault(nil))
	callers := host.asCallers()
	callers.Manifests = collectionManifests{}
	endpoint := &collectionEndpoint{endpoint: &Endpoint{callers: callers}}
	req := connect.NewRequest(&v1.SetCollectionEnabledRequest{Collection: "texts", Enabled: true})
	req.Header().Set("Authorization", "Bearer token-a")
	req.Header().Set(vault.Header, "v1")
	if _, err := endpoint.SetCollectionEnabled(t.Context(), req); connect.CodeOf(err) != connect.CodeUnavailable {
		t.Errorf("without a collection index: %v", err)
	}
	callers.Lent = NewServices(func() Lent {
		return Lent{Collections: pluginindex.CollectionAccess{Sources: pluginindex.NewPluginSources(nil, nil, nil, func() chunking.CutNotes {
			return chunking.NewCutNotes(0)
		}, nil)}}
	})
	if _, err := endpoint.SetCollectionEnabled(t.Context(), req); connect.CodeOf(err) != connect.CodeUnavailable {
		t.Errorf("without a vault: %v", err)
	}
}

type collectionSwitch struct {
	vault.Switch
	current domain.Vault
}

func (s collectionSwitch) With(domain.VaultID) (*vault.Access, error) {
	return &vault.Access{Switch: s}, nil
}

func (s collectionSwitch) GetVault() (domain.Vault, bool) {
	return s.current, s.current.ID != ""
}

func TestCollectionServiceChecksProviderAndSelectedVault(t *testing.T) {
	sources := pluginindex.NewPluginSources(nil, nil, nil, func() chunking.CutNotes { return chunking.NewCutNotes(0) }, nil)
	host := &Endpoint{callers: newCallers().asCallers()}
	endpoint := &collectionEndpoint{endpoint: host}
	request := authorizeAsA(connect.NewRequest(&v1.PublishCollectionSourceRequest{}))
	request.Header().Set(vault.Header, "v1")
	if _, err := endpoint.PublishCollectionSource(t.Context(), request); connect.CodeOf(err) != connect.CodePermissionDenied {
		t.Errorf("no manifests: %v, want permission denied", err)
	}
	host.callers.Manifests = collectionManifests{}
	for _, id := range []domain.VaultID{"", "v2"} {
		host.callers.Lent = NewServices(func() Lent {
			return Lent{Vault: &vault.Access{Switch: collectionSwitch{current: domain.Vault{ID: id}}}, Collections: pluginindex.CollectionAccess{Sources: sources}}
		})
		if _, err := endpoint.PublishCollectionSource(t.Context(), request); connect.CodeOf(err) != connect.CodeNotFound {
			t.Errorf("vault %q: %v, want not found", id, err)
		}
	}
}

func TestCollectionServiceCancellation(t *testing.T) {
	host := newCallers()
	host.vault = vaultOf(newMemoryVault(nil))
	callers := host.asCallers()
	callers.Manifests = collectionManifests{}
	callers.Lent = NewServices(func() Lent {
		return Lent{Vault: host.vault, Collections: pluginindex.CollectionAccess{Sources: pluginindex.NewPluginSources(nil, nil, nil, func() chunking.CutNotes { return chunking.NewCutNotes(0) }, nil)}}
	})
	endpoint := &collectionEndpoint{endpoint: &Endpoint{callers: callers}}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	req := authorizeAsA(connect.NewRequest(&v1.SetCollectionEnabledRequest{Collection: "texts", Enabled: true}))
	req.Header().Set(vault.Header, "v1")
	reply, err := endpoint.SetCollectionEnabled(ctx, req)
	if connect.CodeOf(err) != connect.CodeCanceled || reply.Msg.GetGeneration() != 0 {
		t.Errorf("canceled collection: %v, %v, want canceled with no generation", reply, err)
	}
}

func TestCollectionServiceRequiresItsOwnerAndNamedVault(t *testing.T) {
	host := newCallers()
	host.vault = vaultOf(newMemoryVault(nil))
	callers := host.asCallers()
	callers.Manifests = collectionManifests{}
	sources := pluginindex.NewPluginSources(nil, nil, nil, func() chunking.CutNotes {
		return chunking.NewCutNotes(0)
	}, nil)
	callers.Lent = NewServices(func() Lent {
		return Lent{Vault: host.vault, Collections: pluginindex.CollectionAccess{Sources: sources}}
	})
	endpoint := &Endpoint{callers: callers}
	mux := http.NewServeMux()
	mux.Handle(numenv1connect.NewHostCollectionServiceHandler(&collectionEndpoint{endpoint: endpoint}, endpoint.newPermissionOption()))
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	for _, tc := range []struct {
		token string
		id    string
		code  connect.Code
	}{
		{token: "token-a", id: "v1", code: 0},
		{token: "token-a", id: "", code: connect.CodeInvalidArgument},
		{token: "token-a", id: "unknown", code: connect.CodeNotFound},
		{token: "token-c", id: "v1", code: connect.CodePermissionDenied},
		{token: "unknown", id: "v1", code: connect.CodeUnauthenticated},
	} {
		client := numenv1connect.NewHostCollectionServiceClient(server.Client(), server.URL, connect.WithInterceptors(transport.CreateAuthInterceptor(tc.token)))
		req := connect.NewRequest(&v1.SetCollectionEnabledRequest{Collection: "texts", Enabled: true})
		req.Header().Set(vault.Header, tc.id)
		reply, err := client.SetCollectionEnabled(t.Context(), req)
		if tc.code == 0 {
			if err != nil || reply.Msg.GetGeneration() == 0 {
				t.Fatalf("opening collection: %v, %v", reply, err)
			}
			checkCollectionErrors(t, client, reply.Msg.GetGeneration())
			continue
		}
		if connect.CodeOf(err) != tc.code {
			t.Fatalf("token %q vault %q: %v, want %v", tc.token, tc.id, err, tc.code)
		}
	}
}

func checkCollectionErrors(t *testing.T, client numenv1connect.HostCollectionServiceClient, generation uint64) {
	t.Helper()
	open := connect.NewRequest(&v1.SetCollectionEnabledRequest{Collection: "invalid/name", Enabled: true})
	open.Header().Set(vault.Header, "v1")
	invalid, err := client.SetCollectionEnabled(t.Context(), open)
	if err != nil || invalid.Msg.GetError() != v1.ErrorCode_ERROR_CODE_INVALID || invalid.Msg.GetGeneration() != 0 {
		t.Fatalf("invalid collection: %v, %v", invalid, err)
	}
	publish := connect.NewRequest(&v1.PublishCollectionSourceRequest{
		Collection: "texts", Generation: generation + 1, GroupId: "group", SourceId: "message", Revision: 1,
	})
	publish.Header().Set(vault.Header, "v1")
	stale, err := client.PublishCollectionSource(t.Context(), publish)
	if err != nil || stale.Msg.GetError() != v1.ErrorCode_ERROR_CODE_CONFLICT {
		t.Fatalf("stale publication: %v, %v", stale, err)
	}
}
