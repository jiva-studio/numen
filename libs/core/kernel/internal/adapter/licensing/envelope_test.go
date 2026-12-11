package licensing_test

import (
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/license"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/licensing"
)

func TestEnvelopeRoundTrip(t *testing.T) {
	t.Parallel()
	env := license.Envelope{
		Key:                "CREEM-1234-814A",
		KeyHint:            license.GetKeyHint("CREEM-1234-814A"),
		Provider:           "creem",
		InstanceID:         "li_42",
		InstanceName:       "workstation",
		MachineFingerprint: "fp-1",
		Status:             license.StatusActive,
		ExpiresAt:          time.Date(2027, 1, 2, 3, 4, 5, 0, time.UTC),
		VerifiedAt:         time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC),
		LastSeenAt:         time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC),
	}
	var codec licensing.EnvelopeCodec
	encoded, err := codec.EncodeEnvelope(env)
	if err != nil {
		t.Fatalf("EncodeEnvelope() error = %v", err)
	}
	decoded, err := codec.DecodeEnvelope(encoded)
	if err != nil {
		t.Fatalf("DecodeEnvelope() error = %v", err)
	}
	if decoded != env {
		t.Fatalf("DecodeEnvelope() = %+v, want %+v", decoded, env)
	}
}

func TestEnvelopeEncodesOnlyTheFieldsThatAreSet(t *testing.T) {
	t.Parallel()
	var codec licensing.EnvelopeCodec
	encoded, err := codec.EncodeEnvelope(license.Envelope{Key: "k", Provider: "custom", Status: license.StatusInactive})
	if err != nil {
		t.Fatalf("EncodeEnvelope() error = %v", err)
	}
	want := `{"key":"k","keyHint":"","provider":"custom","machineFingerprint":"","status":"inactive"}`
	if encoded != want {
		t.Fatalf("EncodeEnvelope() = %s, want %s", encoded, want)
	}
}

func TestEnvelopeDecodeRejectsTextThatIsNoJSON(t *testing.T) {
	t.Parallel()
	var codec licensing.EnvelopeCodec
	if _, err := codec.DecodeEnvelope("not json"); err == nil {
		t.Fatal("DecodeEnvelope() returned nil error")
	}
}
