package transcribe_test

import (
	"context"
	"encoding/binary"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/shared/netaddr/checkedint"
	"github.com/jiva-studio/numen/plugins/connections-compute/backend/domain/recording"
	"github.com/jiva-studio/numen/plugins/connections-compute/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/connections-compute/backend/usecase/transcribe"
)

type sessions struct {
	tokens []string
	at     int
}

func (s *sessions) GetToken(context.Context) (string, error) { return s.tokens[s.at], nil }

func (s *sessions) Refresh(context.Context, string) error {
	s.at++
	return nil
}

type server struct {
	accepted   string
	recordings []recording.Recording
	tokens     []string
}

func (s *server) TranscribeFile(_ context.Context, token string, one recording.Recording) (recording.Transcript, error) {
	s.recordings = append(s.recordings, one)
	s.tokens = append(s.tokens, token)
	if token != s.accepted {
		return recording.Transcript{}, session.ErrUnauthenticated
	}
	return recording.Transcript{Segments: []recording.Segment{{End: time.Second, Text: "Feed the cat"}}, Used: time.Second}, nil
}

type ids struct{}

func (ids) NewRequestID() string { return "memo-1" }

func buildWAV(seconds int) []byte {
	wav := []byte("RIFF\x00\x00\x00\x00WAVEfmt ")
	wav = binary.LittleEndian.AppendUint32(wav, 16)
	wav = binary.LittleEndian.AppendUint16(wav, 1)
	wav = binary.LittleEndian.AppendUint16(wav, 1)
	wav = binary.LittleEndian.AppendUint32(wav, 8000)
	wav = binary.LittleEndian.AppendUint32(wav, 16000)
	wav = binary.LittleEndian.AppendUint16(wav, 2)
	wav = binary.LittleEndian.AppendUint16(wav, 16)
	wav = append(wav, "data"...)
	wav = binary.LittleEndian.AppendUint32(wav, checkedint.ClampUint32(seconds*16000))
	return append(wav, make([]byte, seconds*16000)...)
}

func TestExecuteSendsTheRecordingAndSignsInAgainOnceForARefusedToken(t *testing.T) {
	remote := &server{accepted: "session-2"}
	transcription := transcribe.New(transcribe.Deps{Sessions: &sessions{tokens: []string{"session-1", "session-2"}}, Server: remote, IDs: ids{}})
	wav := buildWAV(1)

	transcript, err := transcription.Execute(t.Context(), wav, "en", 0)

	if err != nil || len(transcript.Segments) != 1 || transcript.Segments[0].Text != "Feed the cat" {
		t.Fatalf("transcript = %+v, %v", transcript, err)
	}
	if !slices.Equal(remote.tokens, []string{"session-1", "session-2"}) {
		t.Errorf("sent with %v, want session-1 and then session-2", remote.tokens)
	}
	for _, sent := range remote.recordings {
		if sent.RequestID != "memo-1" || sent.Language != "en" || !slices.Equal(sent.Audio, wav) {
			t.Errorf("sent %q in %q, want memo-1 in en with the recording", sent.RequestID, sent.Language)
		}
	}
}

func TestExecuteSendsNoRecordingOverTheLimitAndNoOtherFile(t *testing.T) {
	remote := &server{accepted: "session-1"}
	transcription := transcribe.New(transcribe.Deps{Sessions: &sessions{tokens: []string{"session-1"}}, Server: remote, IDs: ids{}})

	_, longErr := transcription.Execute(t.Context(), buildWAV(3), "", 2*time.Second)
	_, mp4Err := transcription.Execute(t.Context(), []byte("\x00\x00\x00\x18ftypmp42"), "", 0)

	if !errors.Is(longErr, recording.ErrTooLong) || !errors.Is(mp4Err, recording.ErrNotWAV) || len(remote.recordings) != 0 {
		t.Errorf("errors %v and %v after %d calls, want ErrTooLong and ErrNotWAV and no call", longErr, mp4Err, len(remote.recordings))
	}
}
