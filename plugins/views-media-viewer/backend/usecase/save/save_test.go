package save_test

import (
	"context"
	"errors"
	"os"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/hosttest"
	"github.com/jiva-studio/numen/plugins/views-media-viewer/backend/usecase/save"
)

type stubFiles struct {
	createErr error
	readData  []byte
	readErr   error
}

func (s stubFiles) Read(context.Context, string) ([]byte, domain.FileStat, error) {
	return s.readData, domain.FileStat{}, s.readErr
}

func (s stubFiles) Create(context.Context, string, []byte) error { return s.createErr }

func openStub(s stubFiles) func(domain.VaultID) save.Files {
	return func(domain.VaultID) save.Files { return s }
}

func newRecording() save.Recording {
	return save.Recording{
		VaultID: "garden", Folder: "Recordings", MediaType: "audio/webm;codecs=opus",
		StartedAt: "2026-05-24T10:11:12Z", Content: []byte("captured-audio"),
	}
}

func TestSavingARecordingCreatesTheCapturedBytesAndSavingItAgainReturnsTheSamePath(t *testing.T) {
	rec := newRecording()
	vault := hosttest.CreateOnDisk(t, rec.VaultID, map[string]string{"Talks/First.md": "# First"})
	u := save.New(func(id domain.VaultID) save.Files { return vault.With(id) })

	saved, err := u.Execute(t.Context(), rec)
	if err != nil || saved == "" {
		t.Fatalf("save = %q, %v", saved, err)
	}
	retried, err := u.Execute(t.Context(), rec)
	if err != nil || retried != saved {
		t.Fatalf("retry = %q, %v, want %q", retried, err, saved)
	}
	raw, err := os.ReadFile(vault.Vault().Path + "/" + saved)
	if err != nil || string(raw) != string(rec.Content) {
		t.Errorf("stored audio = %q, %v, want %q", raw, err, rec.Content)
	}
}

func TestARecordingThatCannotMakeAPathIsInvalid(t *testing.T) {
	tests := map[string]func(*save.Recording){
		"empty content":               func(r *save.Recording) { r.Content = nil },
		"empty vault id":              func(r *save.Recording) { r.VaultID = "" },
		"invalid folder":              func(r *save.Recording) { r.Folder = "../bad" },
		"unsupported media type":      func(r *save.Recording) { r.MediaType = "audio/wav" },
		"invalid startedAt timestamp": func(r *save.Recording) { r.StartedAt = "not-a-time" },
	}
	for name, mutate := range tests {
		t.Run(name, func(t *testing.T) {
			rec := newRecording()
			mutate(&rec)

			got, err := save.New(openStub(stubFiles{})).Execute(t.Context(), rec)

			var invalid save.InvalidError
			if !errors.As(err, &invalid) || got != "" {
				t.Fatalf("save = %q, %v, want an InvalidError and no path", got, err)
			}
		})
	}
}

func TestAFileThatCannotBeCreatedIsAnErrorUnlessItContainsTheSameBytes(t *testing.T) {
	rec := newRecording()
	writeErr := errors.New("disk full")
	readErr := errors.New("read failed")
	tests := []struct {
		name  string
		files stubFiles
		want  error
	}{
		{"create failure wraps error", stubFiles{createErr: writeErr}, writeErr},
		{"already exists with different bytes", stubFiles{createErr: host.ErrAlreadyExists, readData: []byte("other-audio")}, host.ErrAlreadyExists},
		{"already exists with read error", stubFiles{createErr: host.ErrAlreadyExists, readData: rec.Content, readErr: readErr}, host.ErrAlreadyExists},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := save.New(openStub(tc.files)).Execute(t.Context(), rec)

			if !errors.Is(err, tc.want) || got != "" {
				t.Fatalf("save = %q, %v, want %v and no path", got, err, tc.want)
			}
		})
	}
}

func TestAFileThatAlreadyContainsTheSameBytesIsSaved(t *testing.T) {
	rec := newRecording()

	got, err := save.New(openStub(stubFiles{createErr: host.ErrAlreadyExists, readData: rec.Content})).Execute(t.Context(), rec)

	if err != nil || got == "" {
		t.Fatalf("save = %q, %v, want the path", got, err)
	}
}
