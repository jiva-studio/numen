package hostendpoint

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"connectrpc.com/connect"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/plugin/hostendpoint/vault"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/transport"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/pluginindex"
	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
	"github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1/numenv1connect"
)

type collectionManifests struct {
	Manifests
}

func (collectionManifests) IsCollectionProvider(pluginID string) bool {
	return pluginID == "md.numen.a"
}

func TestCollectionServiceRequiresItsOwnerAndNamedVault(t *testing.T) {
	host := newCallers()
	host.vault = vaultOf(newMemoryVault(nil))
	callers := host.asCallers()
	callers.Manifests = collectionManifests{}
	sources := pluginindex.NewPluginSources(nil, nil, nil, nil, nil)
	callers.Lent = NewServices(func() Lent {
		return Lent{Vault: host.vault, Collections: sources}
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
			continue
		}
		if connect.CodeOf(err) != tc.code {
			t.Fatalf("token %q vault %q: %v, want %v", tc.token, tc.id, err, tc.code)
		}
	}
}
