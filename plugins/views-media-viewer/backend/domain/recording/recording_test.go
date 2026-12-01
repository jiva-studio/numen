package recording

import (
	"strings"
	"testing"
)

func TestGetPathValidInputs(t *testing.T) {
	tests := []struct {
		name      string
		folder    string
		mediaType string
		startedAt string
		want      string
	}{
		{
			name:      "empty folder webm",
			folder:    "",
			mediaType: "audio/webm",
			startedAt: "2026-04-12T09:30:15.25Z",
			want:      "Recording 2026-04-12 09-30-15.250.webm",
		},
		{
			name:      "nested folder webm with codecs parameter",
			folder:    "Talks/Audio",
			mediaType: "audio/webm; codecs=opus",
			startedAt: "2026-04-12T11:30:15.25+02:00",
			want:      "Talks/Audio/Recording 2026-04-12 09-30-15.250.webm",
		},
		{
			name:      "mp4 format uses m4a extension",
			folder:    "Notes",
			mediaType: "audio/mp4",
			startedAt: "2026-01-02T03:04:05.006Z",
			want:      "Notes/Recording 2026-01-02 03-04-05.006.m4a",
		},
		{
			name:      "ogg format uses ogg extension",
			folder:    "Voice",
			mediaType: "audio/ogg; codecs=opus",
			startedAt: "2026-12-31T23:59:59.999Z",
			want:      "Voice/Recording 2026-12-31 23-59-59.999.ogg",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := GetPath(tc.folder, tc.mediaType, tc.startedAt)
			if err != nil {
				t.Fatalf("GetPath() unexpected error = %v", err)
			}
			if got != tc.want {
				t.Errorf("GetPath() = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestGetPathInvalidInputs(t *testing.T) {
	tests := []struct {
		name      string
		folder    string
		mediaType string
		startedAt string
		wantErr   string
	}{
		{
			name:      "dot folder",
			folder:    ".",
			mediaType: "audio/webm",
			startedAt: "2026-04-12T09:30:15.25Z",
			wantErr:   "invalid recording folder",
		},
		{
			name:      "parent traversal folder",
			folder:    "../outside",
			mediaType: "audio/webm",
			startedAt: "2026-04-12T09:30:15.25Z",
			wantErr:   "invalid recording folder",
		},
		{
			name:      "leading slash folder",
			folder:    "/absolute",
			mediaType: "audio/webm",
			startedAt: "2026-04-12T09:30:15.25Z",
			wantErr:   "invalid recording folder",
		},
		{
			name:      "backslash in folder",
			folder:    `Talks\Audio`,
			mediaType: "audio/webm",
			startedAt: "2026-04-12T09:30:15.25Z",
			wantErr:   "invalid recording folder",
		},
		{
			name:      "colon in folder",
			folder:    "Talks:Audio",
			mediaType: "audio/webm",
			startedAt: "2026-04-12T09:30:15.25Z",
			wantErr:   "invalid recording folder",
		},
		{
			name:      "malformed media type",
			folder:    "Talks",
			mediaType: "",
			startedAt: "2026-04-12T09:30:15.25Z",
		},
		{
			name:      "unsupported audio format",
			folder:    "Talks",
			mediaType: "audio/wav",
			startedAt: "2026-04-12T09:30:15.25Z",
			wantErr:   "unsupported audio recording format",
		},
		{
			name:      "invalid timestamp",
			folder:    "Talks",
			mediaType: "audio/webm",
			startedAt: "not-a-timestamp",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := GetPath(tc.folder, tc.mediaType, tc.startedAt)
			if err == nil {
				t.Fatalf("GetPath() = %q, nil; want error", got)
			}
			if got != "" {
				t.Errorf("GetPath() path = %q on error, want empty", got)
			}
			if tc.wantErr != "" && !strings.Contains(err.Error(), tc.wantErr) {
				t.Errorf("GetPath() error = %q, want substring %q", err.Error(), tc.wantErr)
			}
		})
	}
}
