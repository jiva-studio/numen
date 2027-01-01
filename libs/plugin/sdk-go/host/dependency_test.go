package host_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"connectrpc.com/connect"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/hostcall"
	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
	"github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1/numenv1connect"
)

type dependencyHost struct {
	numenv1connect.UnimplementedHostDependencyServiceHandler
}

func (dependencyHost) FetchModelFile(_ context.Context, req *connect.Request[v1.FetchModelFileRequest]) (*connect.Response[v1.FetchModelFileResponse], error) {
	if req.Header().Get("Authorization") != "Bearer test" || req.Msg.GetUrl() != "https://models.invalid/graph" {
		return connect.NewResponse(&v1.FetchModelFileResponse{Error: v1.ErrorCode_ERROR_CODE_INTERNAL, Detail: "unexpected request"}), nil
	}
	if req.Msg.GetSha256() != "pin" {
		return connect.NewResponse(&v1.FetchModelFileResponse{Error: v1.ErrorCode_ERROR_CODE_INTERNAL, Detail: "checksum mismatch"}), nil
	}
	return connect.NewResponse(&v1.FetchModelFileResponse{Path: "local-model"}), nil
}

func TestDependencyClientReturnsModelPathsAndFetchErrors(t *testing.T) {
	mux := http.NewServeMux()
	mux.Handle(numenv1connect.NewHostDependencyServiceHandler(dependencyHost{}))
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	client := host.NewDependencyClient(hostcall.Endpoint{BaseURL: server.URL, Token: "test"})
	const address = "https://models.invalid/graph"
	if file, err := client.FetchModelFile(t.Context(), address, "pin"); err != nil || file != "local-model" {
		t.Fatalf("file = %q, %v", file, err)
	}
	if file, err := client.FetchModelFile(t.Context(), address, "bad"); err == nil || err.Error() != "checksum mismatch" || file != "" {
		t.Fatalf("bad pin = %q, %v", file, err)
	}
}

type declaredDependencyHost struct {
	numenv1connect.UnimplementedHostDependencyServiceHandler
}

func (declaredDependencyHost) FetchDependency(_ context.Context, req *connect.Request[v1.FetchDependencyRequest]) (*connect.Response[v1.FetchDependencyResponse], error) {
	if req.Header().Get("Authorization") != "Bearer test" {
		return connect.NewResponse(&v1.FetchDependencyResponse{Error: v1.ErrorCode_ERROR_CODE_INTERNAL, Detail: "unexpected request"}), nil
	}
	if req.Msg.GetId() != "speech-encoder" {
		if req.Msg.GetId() == "offline-model" {
			return connect.NewResponse(&v1.FetchDependencyResponse{Error: v1.ErrorCode_ERROR_CODE_INTERNAL, Failure: v1.DependencyFailure_DEPENDENCY_FAILURE_NETWORK, Detail: "fetch failed"}), nil
		}
		return connect.NewResponse(&v1.FetchDependencyResponse{Error: v1.ErrorCode_ERROR_CODE_NOT_FOUND, Detail: "the plugin declares no model " + req.Msg.GetId()}), nil
	}
	return connect.NewResponse(&v1.FetchDependencyResponse{Path: "/models/speech-encoder.onnx"}), nil
}

func TestDependencyClientFetchesADeclaredModelByItsID(t *testing.T) {
	mux := http.NewServeMux()
	mux.Handle(numenv1connect.NewHostDependencyServiceHandler(declaredDependencyHost{}))
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	client := host.NewDependencyClient(hostcall.Endpoint{BaseURL: server.URL, Token: "test"})

	if file, err := client.FetchDependency(t.Context(), "speech-encoder"); err != nil || file != "/models/speech-encoder.onnx" {
		t.Errorf("speech-encoder = %q, %v", file, err)
	}
	file, err := client.FetchDependency(t.Context(), "absent-model")
	if err == nil || err.Error() != "the plugin declares no model absent-model" || file != "" {
		t.Errorf("absent-model = %q, %v, want the detail of the host", file, err)
	}
	if file, err := client.FetchDependency(t.Context(), "offline-model"); file != "" || !errors.Is(err, host.ErrDependencyNetwork) {
		t.Errorf("offline model = %q, %v, want a network error", file, err)
	}
}
