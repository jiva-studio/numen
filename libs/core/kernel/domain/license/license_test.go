package license_test

import (
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/license"
	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
)

func TestMergeDeclarationsCombinesContributorsAndProviders(t *testing.T) {
	t.Parallel()
	grace14 := 14
	grace30 := 30
	decls := license.MergeDeclarations([]license.PluginEntry{
		{
			ID:   "md.numen.b",
			Name: "Plugin B",
			Licenses: []manifest.License{{
				ID:               "sync",
				Title:            "Numen Sync",
				Description:      "Unlocks B",
				OfflineGraceDays: &grace14,
				Providers: []manifest.LicenseProvider{
					{Provider: "dodo", ProductID: "pdt_sup"},
				},
			}},
		},
		{
			ID:   "md.numen.a",
			Name: "Plugin A",
			Licenses: []manifest.License{{
				ID:               "sync",
				Description:      "Unlocks A",
				OfflineGraceDays: &grace30,
				Providers: []manifest.LicenseProvider{
					{Provider: "creem", ProductID: "prod_sup"},
				},
			}},
		},
	})
	if len(decls) != 1 {
		t.Fatalf("len(decls) = %d, want 1", len(decls))
	}
	got := decls[0]
	if got.ID != "sync" || got.Title != "Numen Sync" || got.OfflineGraceDays != 14 {
		t.Fatalf("merged declaration = %+v", got)
	}
	if len(got.Contributors) != 2 || got.Contributors[0].PluginID != "md.numen.a" || got.Contributors[1].PluginID != "md.numen.b" {
		t.Fatalf("contributors = %+v", got.Contributors)
	}
	if len(got.Providers) != 2 || got.Providers[0].Provider != "creem" || got.Providers[1].Provider != "dodo" {
		t.Fatalf("providers = %+v", got.Providers)
	}
}

func TestEvaluateEnvelopeEnforcesMachineFingerprintClockAndGrace(t *testing.T) {
	t.Parallel()
	baseTime := time.Date(2026, 11, 18, 12, 0, 0, 0, time.UTC)
	decl := license.Declaration{
		ID:               "sync",
		Title:            "Numen Sync",
		Providers:        []manifest.LicenseProvider{{Provider: "creem", ProductID: "prod_sup"}},
		OfflineGraceDays: 30,
	}
	validEnv := license.Envelope{
		Key:                "CREEM-KEY-814A",
		KeyHint:            "••••-814A",
		Provider:           "creem",
		InstanceID:         "li_1",
		InstanceName:       "akd-laptop",
		MachineFingerprint: "fp-current",
		Status:             license.StatusActive,
		VerifiedAt:         baseTime,
		LastSeenAt:         baseTime,
		ExpiresAt:          baseTime.Add(15 * 24 * time.Hour),
	}

	// 1. Fresh evaluation on the same machine.
	eval := license.EvaluateEnvelope(validEnv, decl, "fp-current", baseTime.Add(30*time.Minute))
	if !eval.IsActive || !eval.HasKey || eval.Status != license.StatusActive || eval.NeedsValidation {
		t.Fatalf("fresh evaluation = %+v", eval)
	}
	if !eval.EnvelopeChanged || !eval.UpdatedEnvelope.LastSeenAt.Equal(baseTime.Add(30*time.Minute)) {
		t.Fatalf("expected LastSeenAt to advance: %+v", eval)
	}

	// 2. Machine fingerprint mismatch (cloned credentials.json).
	cloned := license.EvaluateEnvelope(validEnv, decl, "fp-other-machine", baseTime.Add(30*time.Minute))
	if cloned.IsActive || cloned.HasKey || cloned.Status != license.StatusInactive {
		t.Fatalf("cloned machine evaluation = %+v, want inactive and hasKey=false", cloned)
	}

	// 3. Clock rollback beyond 48 hours.
	rolledBack := license.EvaluateEnvelope(validEnv, decl, "fp-current", baseTime.Add(-49*time.Hour))
	if rolledBack.IsActive || !rolledBack.HasKey || rolledBack.Status != license.StatusUnverified || !rolledBack.IsClockTampered {
		t.Fatalf("clock rollback evaluation = %+v, want unverified and IsClockTampered=true", rolledBack)
	}

	// 4. Offline grace exceeded (30 days without online verification).
	noExpiryEnv := validEnv
	noExpiryEnv.ExpiresAt = time.Time{}
	pastGrace := license.EvaluateEnvelope(noExpiryEnv, decl, "fp-current", baseTime.Add(31*24*time.Hour))
	if pastGrace.IsActive || pastGrace.Status != license.StatusUnverified || !pastGrace.NeedsValidation {
		t.Fatalf("past offline grace evaluation = %+v, want unverified", pastGrace)
	}

	// 5. Within 72h billing dunning window after ExpiresAt.
	inDunning := license.EvaluateEnvelope(validEnv, decl, "fp-current", baseTime.Add(16*24*time.Hour))
	if !inDunning.IsActive || inDunning.Status != license.StatusActive || !inDunning.NeedsValidation {
		t.Fatalf("dunning window evaluation = %+v, want active with NeedsValidation=true", inDunning)
	}

	// 6. Past 72h billing dunning window after ExpiresAt.
	pastDunning := license.EvaluateEnvelope(validEnv, decl, "fp-current", baseTime.Add(19*24*time.Hour))
	if pastDunning.IsActive || pastDunning.Status != license.StatusExpired {
		t.Fatalf("past dunning window evaluation = %+v, want expired", pastDunning)
	}
}

func TestEvaluateEnvelopeRequiresProviderValidationAfterCustomDeclarationChanges(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 11, 18, 12, 0, 0, 0, time.UTC)
	decl := license.Declaration{ID: "sync", Providers: []manifest.LicenseProvider{{Provider: "creem"}}}
	env := license.Envelope{
		Key: "CUSTOM-KEY", Provider: license.ProviderCustom, MachineFingerprint: "fp-current",
		Status: license.StatusActive, VerifiedAt: now, LastSeenAt: now,
	}
	eval := license.EvaluateEnvelope(env, decl, "fp-current", now)
	if eval.IsActive || !eval.NeedsValidation || eval.Status != license.StatusUnverified {
		t.Fatalf("EvaluateEnvelope() = %+v, want unverified provider activation", eval)
	}
}

func TestNormalizeKeyStripsSpacesAndInvisibleCharacters(t *testing.T) {
	t.Parallel()
	if got := license.NormalizeKey(" \t\n\u200bCREEM-1234-ABCD\u200b \r\n"); got != "CREEM-1234-ABCD" {
		t.Fatalf("NormalizeKey() = %q, want %q", got, "CREEM-1234-ABCD")
	}
	if got := license.NormalizeKey(" \u200b\u200c "); got != "" {
		t.Fatalf("NormalizeKey(whitespace+cf) = %q, want empty", got)
	}
}

func TestGetKeyHintMasksAllButLastFourRunes(t *testing.T) {
	t.Parallel()
	if got := license.GetKeyHint(""); got != "" {
		t.Fatalf("GetKeyHint(\"\") = %q, want empty", got)
	}
	if got := license.GetKeyHint(" \u200b "); got != "" {
		t.Fatalf("GetKeyHint(blank) = %q, want empty", got)
	}
	if got := license.GetKeyHint("ABC"); got != "••••" {
		t.Fatalf("GetKeyHint(\"ABC\") = %q, want \"••••\"", got)
	}
	if got := license.GetKeyHint("ABCD"); got != "••••" {
		t.Fatalf("GetKeyHint(\"ABCD\") = %q, want \"••••\"", got)
	}
	if got := license.GetKeyHint("ABCDE"); got != "••••-BCDE" {
		t.Fatalf("GetKeyHint(\"ABCDE\") = %q, want \"••••-BCDE\"", got)
	}
	if got := license.GetKeyHint("  CREEM-1234-814A\n"); got != "••••-814A" {
		t.Fatalf("GetKeyHint() = %q, want \"••••-814A\"", got)
	}
}
