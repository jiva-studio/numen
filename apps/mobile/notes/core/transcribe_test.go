package core_test

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"connectrpc.com/connect"

	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
	"github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1/numenv1connect"
)

const (
	createText    = "app:file.createText"
	recordingPath = "Lectures/Spring tide.mp3"
)

func writeRecording(t *testing.T, p *phone) {
	t.Helper()
	path := filepath.Join(p.dir, "vault", filepath.FromSlash(recordingPath))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("ID3 the bytes of a lecture on the tides"), 0o600); err != nil {
		t.Fatal(err)
	}
}

func newPhoneClient(p *phone) (*http.Client, string) {
	return &http.Client{Transport: bearerTransport{token: p.core.Token()}}, fmt.Sprintf("http://127.0.0.1:%d", p.port)
}

func readLiveTranscript(ctx context.Context, t *testing.T, texts numenv1connect.TextServiceClient) string {
	t.Helper()
	for {
		live, err := texts.ReadLiveText(ctx, connect.NewRequest(&v1.ReadLiveTextRequest{Path: recordingPath}))
		if err == nil && len(live.Msg.GetSegments()) > 0 {
			lines := make([]string, len(live.Msg.GetSegments()))
			for i, segment := range live.Msg.GetSegments() {
				lines[i] = strings.TrimSpace(segment.GetText())
			}
			return strings.Join(lines, "\n")
		}
		select {
		case <-ctx.Done():
			t.Fatalf("the recording has no live text: %v, %v", live, err)
		case <-time.After(100 * time.Millisecond):
		}
	}
}

// The window of the phone runs Transcribe of Numen Compute on a recording through the commands of the core and reads
// the transcript as the live text of the recording.
func TestTheWindowTranscribesARecordingThroughNumenCompute(t *testing.T) {
	stand := startComputeStandIn(t)
	p, _ := startPhoneOnCompute(t, stand)
	writeRecording(t, p)
	client, address := newPhoneClient(p)
	commands := numenv1connect.NewCommandServiceClient(client, address, connect.WithProtoJSON())
	texts := numenv1connect.NewTextServiceClient(client, address)
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()

	run, err := commands.RunPluginCommand(ctx, connect.NewRequest(&v1.RunPluginCommandRequest{
		Command: createText, Path: recordingPath,
	}))
	if err != nil || run.Msg.GetError() != v1.ErrorCode_ERROR_CODE_UNSPECIFIED {
		t.Fatalf("Transcribe answered %v, %v", run, err)
	}

	if text := readLiveTranscript(ctx, t, texts); text != "The spring tide comes twice a month.\nThe moon pulls the sea." {
		t.Errorf("the transcript reads %q, want what Numen Compute heard", text)
	}
	if sent := stand.compute.ListListenRequests(); len(sent) != 1 || sent[0].ContentType != "audio/mpeg" {
		t.Errorf("Numen Compute got %d recordings, want the one recording", len(sent))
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
