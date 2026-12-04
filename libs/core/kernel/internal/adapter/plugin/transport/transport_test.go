package transport

import (
	"bufio"
	"context"
	"strings"
	"testing"
	"time"
)

func TestGenerateAuthToken(t *testing.T) {
	tok1, err := GenerateAuthToken()
	if err != nil {
		t.Fatalf("GenerateAuthToken failed: %v", err)
	}
	if len(tok1) != 64 {
		t.Fatalf("expected 64 hex characters, got length %d", len(tok1))
	}

	tok2, err := GenerateAuthToken()
	if err != nil {
		t.Fatalf("GenerateAuthToken failed: %v", err)
	}
	if tok1 == tok2 {
		t.Fatal("expected distinct random tokens, got identical")
	}
}

func TestParseReadyLineRequiresNumenReadyPrefix(t *testing.T) {
	tests := []struct {
		line     string
		wantPort int
		wantOk   bool
	}{
		{line: "NUMEN_READY port=8080", wantPort: 8080, wantOk: true},
		{line: "READY port=9999", wantPort: 0, wantOk: false},
		{line: "info: server starting up...", wantPort: 0, wantOk: false},
		{line: "NUMEN_READY port=invalid", wantPort: 0, wantOk: false},
		{line: "NUMEN_READY other=123", wantPort: 0, wantOk: false},
	}

	for _, tt := range tests {
		got, gotOk, err := ParseHandshake(tt.line)
		if err != nil || gotOk != tt.wantOk || got.Port != tt.wantPort {
			t.Errorf("ParseHandshake(%q) = (%d, %v, %v), want (%d, %v, nil)",
				tt.line, got.Port, gotOk, err, tt.wantPort, tt.wantOk)
		}
	}
}

func TestWaitForPasseshakeSuccess(t *testing.T) {
	input := "initializing\nNUMEN_READY port=12345\nready to serve\n"
	ctx, cancel := context.WithTimeout(t.Context(), 200*time.Millisecond)
	defer cancel()

	handshake, err := WaitForHandshake(ctx, bufio.NewReader(strings.NewReader(input)))
	if err != nil {
		t.Fatalf("expected success, got error: %v", err)
	}
	if handshake.Port != 12345 {
		t.Fatalf("expected port 12345, got %d", handshake.Port)
	}
}

func TestWaitForPasseshakeFailure(t *testing.T) {
	input := "initializing\nfailed to start\n"
	ctx, cancel := context.WithTimeout(t.Context(), 200*time.Millisecond)
	defer cancel()

	_, err := WaitForHandshake(ctx, bufio.NewReader(strings.NewReader(input)))
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}
