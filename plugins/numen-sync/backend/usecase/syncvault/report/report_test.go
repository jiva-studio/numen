package report

import (
	"slices"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/health"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/healthkey"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/ports"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/syncvault/syncvaulttest"
)

const recipes domain.VaultID = "recipes"

func TestReport_CountsTheConflictsAndClearsTheirWarningAfterAPassWithoutOne(t *testing.T) {
	warnings := syncvaulttest.NewHealth()
	reporter := NewReporter(warnings, nil, "")
	key := healthkey.Create(keyConflicts, string(recipes))

	for count, want := range map[int]string{1: "1 file changed on two computers", 2: "2 files changed on two computers"} {
		if err := reporter.Report(t.Context(), recipes, ports.PassFindings{Conflicts: count}); err != nil {
			t.Fatal(err)
		}
		if item := warnings.Reported[key]; item.Text != want || item.Severity != health.Warning {
			t.Errorf("item of %d conflicts = %+v, want the warning %q", count, item, want)
		}
	}
	if err := reporter.Report(t.Context(), recipes, ports.PassFindings{}); err != nil {
		t.Fatal(err)
	}
	if item, isRaised := warnings.Reported[key]; isRaised {
		t.Errorf("item = %+v, want it cleared by a pass with no conflict", item)
	}
}

func TestReport_ChangesTheWarningOfClashingNamesOnlyAfterAPassThatLookedForThem(t *testing.T) {
	warnings := syncvaulttest.NewHealth()
	reporter := NewReporter(warnings, nil, "")
	key := healthkey.Create(keyCaseClash, string(recipes))

	for _, step := range []struct {
		name     string
		findings ports.PassFindings
		want     string
	}{
		{"one clash", ports.PassFindings{Clashes: 1, IsClashKnown: true}, "1 file is not synced: its name matches another name"},
		{"a pass that did not look", ports.PassFindings{}, "1 file is not synced: its name matches another name"},
		{"two clashes", ports.PassFindings{Clashes: 2, IsClashKnown: true}, "2 files are not synced: their names match other names"},
		{"no clash", ports.PassFindings{IsClashKnown: true}, ""},
	} {
		if err := reporter.Report(t.Context(), recipes, step.findings); err != nil {
			t.Fatal(err)
		}
		if got := warnings.Reported[key].Text; got != step.want {
			t.Errorf("%s: text = %q, want %q", step.name, got, step.want)
		}
	}
}

func TestReport_ClearsTheErrorOfAFullStorageOnlyForItsOwnVault(t *testing.T) {
	warnings := syncvaulttest.NewHealth()
	reporter := NewReporter(warnings, nil, "")
	key := healthkey.Create(keyStorageFull, string(recipes))

	if err := reporter.Settle(t.Context(), recipes, transfer.QuotaExceededError{Used: 2, Limit: 1}); err != nil {
		t.Fatal(err)
	}
	if err := reporter.Report(t.Context(), "journal", ports.PassFindings{}); err != nil {
		t.Fatal(err)
	}

	item := warnings.Reported[key]
	if item.Text != "Cloud storage is full: changes stay on this device" || item.Severity != health.Error {
		t.Errorf("item = %+v, want the error of the full storage after a pass over another vault", item)
	}
	if err := reporter.Report(t.Context(), recipes, ports.PassFindings{}); err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(warnings.Cleared, key) {
		t.Errorf("cleared = %v, want the error cleared by a pass over its vault", warnings.Cleared)
	}
}
