package policyfile

import (
	"context"
	"errors"
	"os"
	"testing"

	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/domain/retention"
)

func TestPolicyFileKeepsTheLastConfirmedSetting(t *testing.T) {
	dir := t.TempDir()
	store := New(dir)
	if policy, err := store.Read(); err != nil || policy != (retention.Policy{}) {
		t.Fatalf("default: %v, %v", policy, err)
	}
	confirmed, err := retention.ReadPolicy("months", 6)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Save(t.Context(), confirmed); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := store.Save(ctx, retention.Policy{}); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled save: %v", err)
	}
	if policy, err := New(dir).Read(); err != nil || policy != confirmed {
		t.Fatalf("restored policy: %v, %v", policy, err)
	}
}

func TestPolicyFileRejectsIncompleteSettings(t *testing.T) {
	store := New(t.TempDir())
	for _, data := range []string{`{}`, `{"unit":"days"}`, `{"unit":"days","count":0}`, `{"unit":"months","count":`} {
		if err := os.WriteFile(store.path, []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := store.Read(); err == nil {
			t.Fatalf("accepted %s", data)
		}
	}
}
