package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

type fakeCapturer struct{}

func (fakeCapturer) CaptureScreen(_ context.Context, _ Instance, file string) error {
	return os.WriteFile(file, []byte("png"), 0o600)
}

func writeFakeEncoder(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "ffmpeg")
	script := "#!/bin/sh\nfor last; do :; done\nprintf video > \"$last\"\n"
	if err := os.WriteFile(path, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	return path
}

func post(recorder *Recorder, path, remote string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(http.MethodPost, path, nil)
	request.RemoteAddr = remote
	response := httptest.NewRecorder()
	recorder.ServeHTTP(response, request)
	return response
}

func TestRecorderReturnsTheVideoOfTheGuestThatAsked(t *testing.T) {
	recorder := &Recorder{Capturer: fakeCapturer{}, FFmpeg: writeFakeEncoder(t), Dir: t.TempDir()}
	recorder.Add(Instance{Name: "numen-job-a", Host: "10.211.55.34"})

	if code := post(recorder, "/start", "10.211.55.34:50000").Code; code != http.StatusOK {
		t.Fatalf("start answered %d", code)
	}
	response := post(recorder, "/stop", "10.211.55.34:50001")
	if response.Code != http.StatusOK || response.Body.String() != "video" {
		t.Fatalf("stop answered %d %q", response.Code, response.Body.String())
	}
}

func TestRecorderRefusesAGuestItDoesNotKnow(t *testing.T) {
	recorder := &Recorder{Capturer: fakeCapturer{}, FFmpeg: writeFakeEncoder(t), Dir: t.TempDir()}
	if code := post(recorder, "/start", "10.211.55.99:50000").Code; code != http.StatusConflict {
		t.Errorf("start of an unknown guest answered %d", code)
	}
	if code := post(recorder, "/stop", "10.211.55.99:50000").Code; code != http.StatusConflict {
		t.Errorf("stop of an unknown guest answered %d", code)
	}
}

func TestRecorderStopsFilmingWhenTheGuestIsRemoved(t *testing.T) {
	recorder := &Recorder{Capturer: fakeCapturer{}, FFmpeg: writeFakeEncoder(t), Dir: t.TempDir()}
	instance := Instance{Name: "numen-job-b", Host: "10.211.55.35"}
	recorder.Add(instance)
	post(recorder, "/start", "10.211.55.35:1")
	recorder.Remove(instance)
	if code := post(recorder, "/stop", "10.211.55.35:1").Code; code != http.StatusConflict {
		t.Errorf("stop after remove answered %d", code)
	}
}
