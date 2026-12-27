package core

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/reflect/protodesc"
	"google.golang.org/protobuf/reflect/protoregistry"
	"google.golang.org/protobuf/types/descriptorpb"

	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
	"github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1/numenv1connect"
)

func getOpenStreamCount(streams *streamCanceler) int {
	streams.mu.Lock()
	defer streams.mu.Unlock()
	return len(streams.cancels)
}

func TestAStreamThatEndsIsCanceledAndForgotten(t *testing.T) {
	streams := &streamCanceler{}
	var streamCtx context.Context
	handler := withStreamCancel(streams, http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		streamCtx = r.Context()
	}))

	request := httptest.NewRequestWithContext(t.Context(), http.MethodPost, numenv1connect.VaultServiceWatchVaultChangesProcedure, http.NoBody)
	handler.ServeHTTP(httptest.NewRecorder(), request)

	if !errors.Is(streamCtx.Err(), context.Canceled) {
		t.Errorf("context of a stream that ended = %v, want %v", streamCtx.Err(), context.Canceled)
	}
	if got := getOpenStreamCount(streams); got != 0 {
		t.Errorf("%d streams left to cancel after the only stream ended, want 0", got)
	}
}

func TestCancelAllCancelsEveryOpenStreamAndEveryLaterOne(t *testing.T) {
	streams := &streamCanceler{}
	var open []context.Context
	for range 2 {
		ctx, cancel := context.WithCancel(t.Context())
		streams.add(cancel)
		open = append(open, ctx)
	}

	streams.cancelAll()
	for range 2 {
		ctx, cancel := context.WithCancel(t.Context())
		streams.add(cancel)
		open = append(open, ctx)
	}

	for i, ctx := range open {
		if !errors.Is(ctx.Err(), context.Canceled) {
			t.Errorf("stream %d = %v after cancelAll, want %v", i, ctx.Err(), context.Canceled)
		}
	}
}

func TestAUnaryRequestAfterStopKeepsItsContext(t *testing.T) {
	streams := &streamCanceler{}
	streams.cancelAll()
	var requestErr error
	handler := withStreamCancel(streams, http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		requestErr = r.Context().Err()
	}))

	request := httptest.NewRequestWithContext(t.Context(), http.MethodPost, numenv1connect.NoteServiceCreateNoteProcedure, http.NoBody)
	request.Header.Set("Content-Type", "application/json")
	handler.ServeHTTP(httptest.NewRecorder(), request)

	if requestErr != nil {
		t.Errorf("context of a unary request after Stop = %v, want nil", requestErr)
	}
}

const uploadProcedure = "/numen.test.v1.UploadService/Upload"

func registerUploadService(t *testing.T) {
	t.Helper()
	const path = "numen/test/v1/upload.proto"
	if _, err := protoregistry.GlobalFiles.FindFileByPath(path); err == nil {
		return
	}
	chunk := ".numen.test.v1.Chunk"
	file, err := protodesc.NewFile(&descriptorpb.FileDescriptorProto{
		Name:        new(path),
		Package:     new("numen.test.v1"),
		Syntax:      new("proto3"),
		MessageType: []*descriptorpb.DescriptorProto{{Name: new("Chunk")}},
		Service: []*descriptorpb.ServiceDescriptorProto{{
			Name: new("UploadService"),
			Method: []*descriptorpb.MethodDescriptorProto{{
				Name:            new("Upload"),
				InputType:       new(chunk),
				OutputType:      new(chunk),
				ClientStreaming: new(true),
			}},
		}},
	}, protoregistry.GlobalFiles)
	if err != nil {
		t.Fatal(err)
	}
	if err := protoregistry.GlobalFiles.RegisterFile(file); err != nil {
		t.Fatal(err)
	}
}

func TestIsStreamingRequest_ClassifiesByPathBeforeContentType(t *testing.T) {
	registerUploadService(t)
	cases := []struct {
		name        string
		path        string
		contentType string
		want        bool
	}{
		// The protocol of numen has no client-streaming method.
		{"client stream", uploadProcedure, "application/json", true},
		{"a path that names a service and no method, sent as a stream", "/numen.v1/VaultService", "application/connect+proto", true},
		{"a path that names a service and no method, sent as unary", "/numen.v1/VaultService", "application/json", false},
		{"a stream type with a broken parameter", "/custom.v1.PluginService/StreamEvents", "application/connect+proto; charset", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			request := httptest.NewRequestWithContext(t.Context(), http.MethodPost, tc.path, http.NoBody)
			request.Header.Set("Content-Type", tc.contentType)
			if got := isStreamingRequest(request); got != tc.want {
				t.Errorf("isStreamingRequest(%q, %q) = %v, want %v", tc.path, tc.contentType, got, tc.want)
			}
		})
	}
}

func TestIsStreamingRequest_CountsAServerSentEventsRequestAsAStream(t *testing.T) {
	cases := []struct {
		name   string
		accept string
		want   bool
	}{
		{"events", "text/event-stream", true},
		{"events with a parameter", "text/event-stream; charset=utf-8", true},
		{"events with a broken parameter", "text/event-stream; charset", false},
		{"JSON", "application/json", false},
		{"no accept", "", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			request := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/md.numen.sync/WatchStatus", http.NoBody)
			request.Header.Set("Content-Type", "application/json")
			if tc.accept != "" {
				request.Header.Set("Accept", tc.accept)
			}
			if got := isStreamingRequest(request); got != tc.want {
				t.Errorf("isStreamingRequest with Accept %q = %v, want %v", tc.accept, got, tc.want)
			}
		})
	}
}

func TestStreamThatArrivesAfterStopIsCanceledAtOnce(t *testing.T) {
	streams := &streamCanceler{}
	streams.cancelAll()
	var streamErr error
	handler := withStreamCancel(streams, http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		streamErr = r.Context().Err()
	}))

	request := httptest.NewRequestWithContext(t.Context(), http.MethodPost, numenv1connect.VaultServiceWatchVaultChangesProcedure, http.NoBody)
	handler.ServeHTTP(httptest.NewRecorder(), request)

	if !errors.Is(streamErr, context.Canceled) {
		t.Errorf("context of a stream that arrived after Stop = %v, want %v", streamErr, context.Canceled)
	}
}

func TestIsStreamingRequest_ClassifiesByConnectMethodKind(t *testing.T) {
	cases := []struct {
		name        string
		path        string
		contentType string
		want        bool
	}{
		{
			name:        "watch server stream",
			path:        numenv1connect.VaultServiceWatchVaultChangesProcedure,
			contentType: "application/grpc",
			want:        true,
		},
		{
			name:        "connection call server stream",
			path:        numenv1connect.ConnectionCallServiceCallProcedure,
			contentType: "application/grpc",
			want:        true,
		},
		{
			name:        "provider call server stream",
			path:        numenv1connect.ProviderServiceCallProcedure,
			contentType: "application/grpc",
			want:        true,
		},
		{
			name:        "host queue enqueue work stream",
			path:        numenv1connect.HostQueueServiceEnqueueWorkProcedure,
			contentType: "application/grpc",
			want:        true,
		},
		{
			name:        "known unary rpc stays unary",
			path:        numenv1connect.NoteServiceCreateNoteProcedure,
			contentType: "application/connect+proto",
			want:        false,
		},
		{
			name:        "connection call unary rpc stays unary",
			path:        numenv1connect.ConnectionCallServiceListRowsProcedure,
			contentType: "application/json",
			want:        false,
		},
		{
			name:        "unregistered connect streaming request",
			path:        "/custom.v1.PluginService/StreamEvents",
			contentType: "application/connect+proto",
			want:        true,
		},
		{
			name:        "unregistered unary request",
			path:        "/custom.v1.PluginService/GetItem",
			contentType: "application/json",
			want:        false,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, "http://127.0.0.1"+tc.path, nil)
			if err != nil {
				t.Fatal(err)
			}
			if tc.contentType != "" {
				req.Header.Set("Content-Type", tc.contentType)
			}
			if got := isStreamingRequest(req); got != tc.want {
				t.Errorf("isStreamingRequest(%q, %q) = %v, want %v", tc.path, tc.contentType, got, tc.want)
			}
		})
	}
}

func TestStop_CancelsWatchStreamWithoutTimingOut(t *testing.T) {
	core := NewCore()
	port := startIn(t, core, t.TempDir())

	client := numenv1connect.NewVaultServiceClient(
		http.DefaultClient,
		fmt.Sprintf("http://127.0.0.1:%d", port),
	)
	req := connect.NewRequest(&v1.WatchVaultChangesRequest{})
	req.Header().Set("Authorization", "Bearer "+core.Token())
	stream, err := client.WatchVaultChanges(t.Context(), req)
	if err != nil {
		t.Fatalf("WatchVaultChanges: %v", err)
	}
	t.Cleanup(func() {
		if closeErr := stream.Close(); closeErr != nil {
			t.Error(closeErr)
		}
	})
	if !stream.Receive() {
		t.Fatalf("WatchVaultChanges closed before initial message: %v", stream.Err())
	}

	if err := core.Stop(); err != nil {
		t.Fatalf("Stop() with open WatchVaultChanges stream = %v, want nil", err)
	}
	if stream.Receive() {
		t.Error("WatchVaultChanges remained open after Stop()")
	}
}

type blockingConnectionCallHandler struct {
	numenv1connect.UnimplementedConnectionCallServiceHandler
}

func (blockingConnectionCallHandler) Call(
	ctx context.Context,
	_ *connect.Request[v1.ConnectionCallServiceCallRequest],
	stream *connect.ServerStream[v1.ConnectionCallServiceCallResponse],
) error {
	if err := stream.Send(&v1.ConnectionCallServiceCallResponse{}); err != nil {
		return err
	}
	<-ctx.Done()
	return ctx.Err()
}

func TestStop_CancelsConnectionCallStreamWithoutTimingOut(t *testing.T) {
	core := NewCore()
	startIn(t, core, t.TempDir())

	var listenConfig net.ListenConfig
	listener, err := listenConfig.Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	mux.Handle(numenv1connect.NewConnectionCallServiceHandler(blockingConnectionCallHandler{}))
	streams := &streamCanceler{}
	streamServer := &http.Server{
		ReadHeaderTimeout: readHeaderTimeout,
		Handler:           withStreamCancel(streams, mux),
	}
	serveErr := make(chan error, 1)
	go func() { serveErr <- streamServer.Serve(listener) }()

	core.mu.Lock()
	live := core.running.server
	core.running.server = streamServer
	core.running.streams = streams
	core.mu.Unlock()
	// Stop waits for the serve of the core to end, and only the server it was swapped for is shut down by Stop.
	if err := live.Close(); err != nil {
		t.Fatal(err)
	}

	client := numenv1connect.NewConnectionCallServiceClient(
		http.DefaultClient,
		"http://"+listener.Addr().String(),
	)
	stream, err := client.Call(t.Context(), connect.NewRequest(&v1.ConnectionCallServiceCallRequest{}))
	if err != nil {
		t.Fatalf("ConnectionCallService.Call: %v", err)
	}
	t.Cleanup(func() {
		if closeErr := stream.Close(); closeErr != nil {
			t.Error(closeErr)
		}
	})
	if !stream.Receive() {
		t.Fatalf("ConnectionCallService.Call closed before initial message: %v", stream.Err())
	}

	stopDone := make(chan error, 1)
	go func() {
		stopDone <- core.Stop()
	}()
	timer := time.NewTimer(shutdownTimeout / 2)
	defer timer.Stop()
	select {
	case err := <-stopDone:
		if err != nil {
			t.Fatalf("Stop() with open ConnectionCallService.Call stream = %v, want nil", err)
		}
	case <-timer.C:
		t.Fatalf("Stop() did not finish within %v", shutdownTimeout/2)
	}
	if stream.Receive() {
		t.Error("ConnectionCallService.Call remained open after Stop()")
	}
	if err := <-serveErr; err != nil && !errors.Is(err, http.ErrServerClosed) {
		t.Errorf("Serve() = %v, want http.ErrServerClosed", err)
	}
}

// The page follows the status of Numen Sync as Server-Sent Events, which carry no connect content type. The platform
// stops the core each time Numen leaves the screen, and an open stream of events must not hold that stop.
func TestStop_CancelsAnEventStreamWithoutTimingOut(t *testing.T) {
	core := NewCore()
	startIn(t, core, t.TempDir())

	var listenConfig net.ListenConfig
	listener, err := listenConfig.Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	events := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		if _, err := io.WriteString(w, "data: {}\n\n"); err != nil {
			return
		}
		if err := http.NewResponseController(w).Flush(); err != nil {
			return
		}
		<-r.Context().Done()
	})
	streams := &streamCanceler{}
	streamServer := &http.Server{
		ReadHeaderTimeout: readHeaderTimeout,
		Handler:           withStreamCancel(streams, events),
	}
	serveErr := make(chan error, 1)
	go func() { serveErr <- streamServer.Serve(listener) }()

	core.mu.Lock()
	live := core.running.server
	core.running.server = streamServer
	core.running.streams = streams
	core.mu.Unlock()
	// Stop waits for the serve of the core to end, and only the server it was swapped for is shut down by Stop.
	if err := live.Close(); err != nil {
		t.Fatal(err)
	}

	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, "http://"+listener.Addr().String()+"/md.numen.sync/WatchStatus", strings.NewReader("{}"))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "text/event-stream")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("WatchStatus: %v", err)
	}
	t.Cleanup(func() {
		if err := res.Body.Close(); err != nil {
			t.Error(err)
		}
	})
	first := make([]byte, len("data: {}\n\n"))
	if _, err := io.ReadFull(res.Body, first); err != nil {
		t.Fatalf("WatchStatus closed before its first event: %v", err)
	}

	stopDone := make(chan error, 1)
	go func() {
		stopDone <- core.Stop()
	}()
	timer := time.NewTimer(shutdownTimeout / 2)
	defer timer.Stop()
	select {
	case err := <-stopDone:
		if err != nil {
			t.Fatalf("Stop() with an open event stream = %v, want nil", err)
		}
	case <-timer.C:
		t.Fatalf("Stop() did not finish within %v", shutdownTimeout/2)
	}
	if err := <-serveErr; err != nil && !errors.Is(err, http.ErrServerClosed) {
		t.Errorf("Serve() = %v, want http.ErrServerClosed", err)
	}
}
