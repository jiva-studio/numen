package hostendpoint

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"testing"

	"connectrpc.com/connect"

	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/transport"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/provision"
	"github.com/jiva-studio/numen/libs/core/kernel/port/pluginport"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/plugindependency"
	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
	"github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1/numenv1connect"
)

func TestDependencyServiceWithoutUseCases(t *testing.T) {
	callers := newCallers().asCallers()
	endpoint := &dependencyEndpoint{endpoint: &Endpoint{callers: callers}}
	model := authorizeAsA(connect.NewRequest(&v1.FetchModelFileRequest{}))
	declared := authorizeAsA(connect.NewRequest(&v1.FetchDependencyRequest{}))
	for _, services := range []DependencyCalls{nil, DependencyUseCases{}} {
		endpoint.endpoint.callers.Dependencies = services
		_, fetchErr := endpoint.FetchModelFile(t.Context(), model)
		_, declaredErr := endpoint.FetchDependency(t.Context(), declared)
		checkHostCodes(t, connect.CodeUnavailable, map[string]error{"model": fetchErr, "declared": declaredErr})
	}
}

func TestDependencyClientRequiresAnAuthenticatedRequest(t *testing.T) {
	registry := provision.NewObservedRegistry(nil, provision.NewPlaceholderProvisioner(t.TempDir()))
	callers := newCallers().asCallers()
	callers.Dependencies = DependencyUseCases{Model: plugindependency.NewFetch(func() pluginport.DependencyRegistry { return registry })}
	mux := http.NewServeMux()
	mux.Handle(numenv1connect.NewHostDependencyServiceHandler(&dependencyEndpoint{endpoint: &Endpoint{callers: callers}}))
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	const address = "https://models.invalid/selected.onnx"
	client := numenv1connect.NewHostDependencyServiceClient(server.Client(), server.URL)
	call := func(token, sum string) (*connect.Response[v1.FetchModelFileResponse], error) {
		req := connect.NewRequest(&v1.FetchModelFileRequest{Url: address, Sha256: sum})
		req.Header().Set("Authorization", "Bearer "+token)
		return client.FetchModelFile(t.Context(), req)
	}
	if _, err := call("unrecognized", ""); connect.CodeOf(err) != connect.CodeUnauthenticated {
		t.Fatalf("unauthenticated request = %v", err)
	}
	invalid, err := call("token-a", "bogus")
	if err != nil || invalid.Msg.GetError() == v1.ErrorCode_ERROR_CODE_UNSPECIFIED || invalid.Msg.GetDetail() == "" || invalid.Msg.GetPath() != "" {
		t.Fatalf("invalid pin response = %v, %v", invalid, err)
	}
	answer, err := call("token-a", strings.Repeat("0", 64))
	if err != nil {
		t.Fatal(err)
	}
	file := answer.Msg.GetPath()
	if _, err := os.Stat(file); err != nil {
		t.Fatal(err)
	}
}

func TestFetchModelFileNeedsTheDependencyFetchPermission(t *testing.T) {
	dir := t.TempDir()
	registry := provision.NewObservedRegistry(nil, provision.NewPlaceholderProvisioner(dir))
	fakeCallers := newCallers()
	callers := fakeCallers.asCallers()
	callers.Dependencies = DependencyUseCases{Model: plugindependency.NewFetch(func() pluginport.DependencyRegistry { return registry })}
	endpoint, err := Open(t.Context(), Address, callers, AccountCalls{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := endpoint.Close(context.WithoutCancel(t.Context())); err != nil {
			t.Error(err)
		}
	})
	base := fmt.Sprintf("http://127.0.0.1:%d", endpoint.GetPort())
	call := func(token string) (*connect.Response[v1.FetchModelFileResponse], error) {
		client := numenv1connect.NewHostDependencyServiceClient(http.DefaultClient, base, connect.WithInterceptors(transport.CreateAuthInterceptor(token)))
		return client.FetchModelFile(t.Context(), connect.NewRequest(&v1.FetchModelFileRequest{Url: "https://models.invalid/selected.onnx", Sha256: strings.Repeat("0", 64)}))
	}

	_, refused := call("token-b")

	if connect.CodeOf(refused) != connect.CodePermissionDenied {
		t.Fatalf("a plugin without dependency:fetch got %v, want permission denied", refused)
	}
	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 0 {
		t.Errorf("the refused call provisioned %v (%v)", entries, err)
	}
	if _, err := call("token-a"); err != nil {
		t.Fatalf("a plugin with dependency:fetch got %v", err)
	}
	if !slices.Equal(fakeCallers.checked, []string{"md.numen.b dependency:fetch", "md.numen.a dependency:fetch"}) {
		t.Errorf("checked %v, want dependency:fetch checked for each call", fakeCallers.checked)
	}
}
