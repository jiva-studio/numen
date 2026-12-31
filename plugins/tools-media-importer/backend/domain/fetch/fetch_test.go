package fetch

import (
	"errors"
	"testing"
)

func TestNewDefaultConfig(t *testing.T) {
	cfg := NewDefaultConfig()
	if cfg.CopyMaxSize != 0 {
		t.Errorf("CopyMaxSize = %d, want no limit", cfg.CopyMaxSize)
	}
	if cfg.Video.Command != nil || cfg.Video.Arguments != nil || cfg.Video.Environment != nil {
		t.Errorf("Video = %+v, want zero Tool", cfg.Video)
	}
	if cfg.Sound.Command != nil || cfg.Sound.Arguments != nil || cfg.Sound.Environment != nil {
		t.Errorf("Sound = %+v, want zero Tool", cfg.Sound)
	}
}

func TestCertificateErrorPreservesTheProgramFailure(t *testing.T) {
	failure := errors.New("certificate verification failed")
	if !errors.Is(&CertificateError{Err: failure}, failure) {
		t.Error("CertificateError lost the program failure")
	}
}

func TestParseMedia(t *testing.T) {
	cases := []struct {
		name   string
		input  string
		want   Media
		wantOK bool
	}{
		{name: "empty defaults to video", input: "", want: MediaVideo, wantOK: true},
		{name: "video", input: "video", want: MediaVideo, wantOK: true},
		{name: "audio", input: "audio", want: MediaAudio, wantOK: true},
		{name: "unknown falls back to video and false", input: "captions", want: MediaVideo, wantOK: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := ParseMedia(tc.input)
			if got != tc.want || ok != tc.wantOK {
				t.Errorf("ParseMedia(%q) = (%q, %v), want (%q, %v)", tc.input, got, ok, tc.want, tc.wantOK)
			}
		})
	}
}
