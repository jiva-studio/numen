package besthealth_test

import (
	"context"
	"errors"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/health"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/healthkey"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/internal/adapter/besthealth"
)

type refusing struct{}

func (refusing) Report(context.Context, health.Item) error { return errors.New("invalid_argument") }
func (refusing) Clear(context.Context, string) error       { return errors.New("invalid_argument") }

func TestRefusedReportsAreLoggedAndNeverReturned(t *testing.T) {
	var warned []string
	reports := besthealth.New(refusing{}, func(message string, _ error) { warned = append(warned, message) })
	if err := reports.Report(t.Context(), health.Item{Key: "Bad/Key", Severity: health.Warning, Text: "x"}); err != nil {
		t.Fatalf("Report returned %v", err)
	}
	if err := reports.Clear(t.Context(), "Bad/Key"); err != nil {
		t.Fatalf("Clear returned %v", err)
	}
	if len(warned) != 2 {
		t.Fatalf("warned %d times, want 2", len(warned))
	}
}

type accepting struct{}

func (accepting) Report(context.Context, health.Item) error { return nil }
func (accepting) Clear(context.Context, string) error       { return nil }

func TestGetErrorReturnsTheFirstRaisedErrorUntilItIsCleared(t *testing.T) {
	ctx := t.Context()
	reports := besthealth.New(accepting{}, func(string, error) {})
	if text, _ := reports.GetError(); text != "" {
		t.Fatalf("GetError before any report = %q, want empty", text)
	}
	if err := reports.Report(ctx, health.Item{Key: "busy", Severity: health.Warning, Text: "The sync server is busy"}); err != nil {
		t.Fatal(err)
	}
	if err := reports.Report(ctx, health.Item{Key: "revoked", Severity: health.Error, Text: "This device was revoked"}); err != nil {
		t.Fatal(err)
	}
	if err := reports.Report(ctx, health.Item{Key: "full", Severity: health.Error, Text: "Cloud storage is full"}); err != nil {
		t.Fatal(err)
	}
	if text, _ := reports.GetError(); text != "This device was revoked" {
		t.Fatalf("GetError = %q, want the first error raised", text)
	}
	if err := reports.Report(ctx, health.Item{Key: "revoked", Severity: health.Warning, Text: "This device was revoked"}); err != nil {
		t.Fatal(err)
	}
	if text, _ := reports.GetError(); text != "Cloud storage is full" {
		t.Fatalf("GetError after the first error became a warning = %q, want the second error", text)
	}
	if err := reports.Clear(ctx, "full"); err != nil {
		t.Fatal(err)
	}
	if text, _ := reports.GetError(); text != "" {
		t.Fatalf("GetError after every error was cleared = %q, want empty", text)
	}
}

func TestClearVaultClearsOnlyTheErrorsOfThatVault(t *testing.T) {
	ctx := t.Context()
	reports := besthealth.New(accepting{}, func(string, error) {})
	recipes, journal := domain.VaultID("recipes"), domain.VaultID("journal")
	if err := reports.Report(ctx, health.Item{Key: healthkey.Create("storage-full", string(recipes)), Severity: health.Error, Text: "Cloud storage is full"}); err != nil {
		t.Fatal(err)
	}
	rejected := health.Item{
		Key: healthkey.Create("storage-rejected", string(journal)), Severity: health.Error, Text: "health.rejected", Params: map[string]string{"count": "2"},
	}
	if err := reports.Report(ctx, rejected); err != nil {
		t.Fatal(err)
	}

	if err := reports.ClearVault(ctx, recipes); err != nil {
		t.Fatal(err)
	}

	if text, params := reports.GetError(); text != "health.rejected" || params["count"] != "2" {
		t.Fatalf("GetError after the errors of recipes were cleared = %q %v, want the error of journal", text, params)
	}
}

func TestIsRaisedReportsAnItemOfAnySeverityUntilItIsCleared(t *testing.T) {
	for _, severity := range []health.Severity{health.Warning, health.Error} {
		reports := besthealth.New(accepting{}, func(string, error) {})
		if reports.IsRaised("subscription-needed") {
			t.Fatal("IsRaised before any report = true")
		}
		if err := reports.Report(t.Context(), health.Item{Key: "subscription-needed", Severity: severity, Text: "x"}); err != nil {
			t.Fatal(err)
		}
		if !reports.IsRaised("subscription-needed") {
			t.Errorf("IsRaised after a report at severity %v = false", severity)
		}
		if err := reports.Clear(t.Context(), "subscription-needed"); err != nil {
			t.Fatal(err)
		}
		if reports.IsRaised("subscription-needed") {
			t.Errorf("IsRaised after the clear at severity %v = true", severity)
		}
	}
}
