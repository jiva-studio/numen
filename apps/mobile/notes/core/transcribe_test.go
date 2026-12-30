package core_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"connectrpc.com/connect"

	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
	"github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1/numenv1connect"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/fakecompute"
)

const (
	createText     = "app:file.createText"
	recordingPath  = "Lectures/Spring tide.mp3"
	recordingBytes = "ID3 the bytes of a lecture on the tides"
)

func getVaultFile(p *phone, path string) string {
	return filepath.Join(p.dir, "vault", filepath.FromSlash(path))
}

func writeRecording(t *testing.T, p *phone, recording, content string) {
	t.Helper()
	path := getVaultFile(p, recording)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func newPhoneClient(p *phone) (*http.Client, string) {
	return &http.Client{Transport: bearerTransport{token: p.core.Token()}}, fmt.Sprintf("http://127.0.0.1:%d", p.port)
}

func readLiveTranscript(ctx context.Context, t *testing.T, texts numenv1connect.TextServiceClient, path string) string {
	t.Helper()
	for {
		live, err := texts.ReadLiveText(ctx, connect.NewRequest(&v1.ReadLiveTextRequest{Path: path}))
		if err == nil && len(live.Msg.GetSegments()) > 0 {
			lines := make([]string, len(live.Msg.GetSegments()))
			for i, segment := range live.Msg.GetSegments() {
				lines[i] = strings.TrimSpace(segment.GetText())
			}
			return strings.Join(lines, "\n")
		}
		select {
		case <-ctx.Done():
			t.Fatalf("%s has no live text: %v, %v", path, live, err)
		case <-time.After(100 * time.Millisecond):
		}
	}
}

// The window of the phone runs Transcribe of Numen Compute on a recording through the commands of the core and reads
// the transcript as the live text of the recording.
func TestTheWindowTranscribesARecordingThroughNumenCompute(t *testing.T) {
	stand := startComputeStandIn(t)
	p, _ := startPhoneOnCompute(t, stand)
	writeRecording(t, p, recordingPath, recordingBytes)
	client, address := newPhoneClient(p)
	commands := numenv1connect.NewCommandServiceClient(client, address, connect.WithProtoJSON())
	texts := numenv1connect.NewTextServiceClient(client, address)
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()

	runTranscribe(ctx, t, commands, recordingPath)

	if text := readLiveTranscript(ctx, t, texts, recordingPath); text != "The spring tide comes twice a month.\nThe moon pulls the sea." {
		t.Errorf("the transcript reads %q, want what Numen Compute heard", text)
	}
	if sent := stand.compute.ListListenRequests(); len(sent) != 1 || sent[0].ContentType != "audio/mpeg" {
		t.Errorf("Numen Compute got %d recordings, want the one recording", len(sent))
	}
}

func runTranscribe(ctx context.Context, t *testing.T, commands numenv1connect.CommandServiceClient, path string) {
	t.Helper()
	run, err := commands.RunPluginCommand(ctx, connect.NewRequest(&v1.RunPluginCommandRequest{Command: createText, Path: path}))
	if err != nil || run.Msg.GetError() != v1.ErrorCode_ERROR_CODE_UNSPECIFIED {
		t.Fatalf("Transcribe of %s answered %v, %v", path, run, err)
	}
}

func TestThePhoneFollowsTheTaskOfOneRecording(t *testing.T) {
	stand := startComputeStandIn(t)
	allow := make(chan struct{})
	release := sync.OnceFunc(func() { close(allow) })
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == fakecompute.ListenPath {
			select {
			case <-allow:
			case <-r.Context().Done():
				return
			}
		}
		stand.compute.ServeHTTP(w, r)
	}))
	t.Cleanup(server.Close)
	stand.url = server.URL
	p, _ := startPhoneOnCompute(t, stand)
	defer release()
	writeRecording(t, p, recordingPath, recordingBytes)
	client, address := newPhoneClient(p)
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()
	runTranscribe(ctx, t, numenv1connect.NewCommandServiceClient(client, address), recordingPath)
	window := numenv1connect.NewWindowServiceClient(client, address, connect.WithProtoJSON())
	stream, err := window.WatchTasks(ctx, connect.NewRequest(&v1.WatchTasksRequest{
		WindowId:    "editor",
		TextSubject: &v1.TextTaskSubject{VaultId: getOpenVaultID(t, p), Path: recordingPath, Kind: "transcript"},
	}))
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := stream.Close(); err != nil {
			t.Error(err)
		}
	}()
	if !stream.Receive() {
		t.Fatalf("the task stream ended: %v", stream.Err())
	}
	tasks := stream.Msg().GetTasks()
	if len(tasks) != 1 || tasks[0].GetPluginId() != computePlugin || tasks[0].GetFailureReason() != "" {
		t.Fatalf("got %v, want the running transcription", tasks)
	}
	release()
	for stream.Receive() {
		if len(stream.Msg().GetTasks()) == 0 {
			if stream.Msg().GetTextSubject().GetPath() != recordingPath {
				t.Errorf("the final snapshot names %v, want %s", stream.Msg().GetTextSubject(), recordingPath)
			}
			return
		}
	}
	t.Fatalf("the task stream ended before the transcription: %v", stream.Err())
}

// The server counts every recording it is sent, so the transcript of a recording that was renamed meanwhile belongs to
// the renamed file, and a second Transcribe sends nothing.
func TestARecordingRenamedWhileNumenComputeTranscribesItIsSentOnce(t *testing.T) {
	const renamedPath, laterPath, laterBytes = "Lectures/The spring tide.mp3", "Lectures/Neap tide.mp3", "ID3 the bytes of a lecture on the neap tide"
	stand := startComputeStandIn(t)
	var p *phone
	rename := sync.OnceValue(func() error {
		return os.Rename(getVaultFile(p, recordingPath), getVaultFile(p, renamedPath))
	})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == fakecompute.ListenPath {
			if err := rename(); err != nil {
				t.Errorf("rename the recording: %v", err)
			}
		}
		stand.compute.ServeHTTP(w, r)
	}))
	t.Cleanup(server.Close)
	stand.url = server.URL
	p, _ = startPhoneOnCompute(t, stand)
	writeRecording(t, p, recordingPath, recordingBytes)
	writeRecording(t, p, laterPath, laterBytes)
	client, address := newPhoneClient(p)
	commands := numenv1connect.NewCommandServiceClient(client, address, connect.WithProtoJSON())
	texts := numenv1connect.NewTextServiceClient(client, address)
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()

	runTranscribe(ctx, t, commands, recordingPath)
	if text := readLiveTranscript(ctx, t, texts, renamedPath); text != "The spring tide comes twice a month.\nThe moon pulls the sea." {
		t.Errorf("the transcript of the renamed recording reads %q, want what Numen Compute heard", text)
	}

	// The recordings are transcribed one after another, so the transcript of the later one ends the run of the renamed one.
	runTranscribe(ctx, t, commands, renamedPath)
	runTranscribe(ctx, t, commands, laterPath)
	readLiveTranscript(ctx, t, texts, laterPath)
	var sent []string
	for _, one := range stand.compute.ListListenRequests() {
		sent = append(sent, string(one.Body))
	}
	if want := []string{recordingBytes, laterBytes}; !slices.Equal(sent, want) {
		t.Errorf("Numen Compute got %q, want %q", sent, want)
	}
}

// Of the commands and the texts the phone serves only the runs of the handlers that create the text of a file and the
// reading of the live text.
func TestThePhoneServesNoOtherCommandOrTextCall(t *testing.T) {
	p := startPhone(t, t.TempDir(), newMemoryKeyVault())

	refused := map[string]any{
		numenv1connect.CommandServiceListCommandsProcedure:         map[string]any{},
		numenv1connect.CommandServiceListCommandItemsProcedure:     map[string]any{"path": recordingPath},
		numenv1connect.CommandServiceRunPluginCommandProcedure:     map[string]any{"pluginId": computePlugin, "command": "sync.now"},
		numenv1connect.TextServiceCreateTextEditProcedure:          map[string]any{"path": recordingPath},
		numenv1connect.TextVersionServiceListVersionItemsProcedure: map[string]any{"path": recordingPath},
		numenv1connect.WindowServiceCancelTaskProcedure:            map[string]any{"windowId": "editor"},
		numenv1connect.WindowServiceGetCurrentVaultProcedure:       map[string]any{"windowId": "editor"},
		numenv1connect.WindowServiceWatchWindowCloseProcedure:      map[string]any{"windowId": "editor"},
		numenv1connect.WindowServiceReportPendingWorkProcedure:     map[string]any{"windowId": "editor"},
	}
	for path, body := range refused {
		if status, answer := p.send(t, path, body, true); status != http.StatusNotFound {
			t.Errorf("%s answered %d: %s, want it not served", path, status, answer)
		}
	}
	if status, answer := p.send(t, numenv1connect.TextServiceReadLiveTextProcedure, map[string]any{"path": "Absent.mp3"}, false); status != http.StatusUnauthorized {
		t.Errorf("ReadLiveText without the token answered %d: %s", status, answer)
	}
}
