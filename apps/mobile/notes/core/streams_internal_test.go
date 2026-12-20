package core

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"google.golang.org/protobuf/reflect/protodesc"
	"google.golang.org/protobuf/reflect/protoregistry"
	"google.golang.org/protobuf/types/descriptorpb"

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
			request := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/md.numen.tools.sync/WatchStatus", http.NoBody)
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
