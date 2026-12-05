package licensing_test

import (
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/license"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/licensing"
)

func TestAnEnvelopeReadsBackAsItWasWritten(t *testing.T) {
	t.Parallel()
	env := license.Envelope{
		Key:                "CREEM-1234-814A",
		KeyHint:            license.GetKeyHint("CREEM-1234-814A"),
		Provider:           "creem",
		InstanceID:         "li_42",
		InstanceName:       "workstation",
		MachineFingerprint: "fp-1",
		Status:             license.StatusActive,
		ExpiresAt:          "2027-01-02T03:04:05Z",
		VerifiedAt:         "2026-12-01T00:00:00Z",
		LastSeenAt:         "2026-12-02T00:00:00Z",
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

func TestAnEnvelopeWithoutOptionalFieldsLeavesThemOutOfTheJSON(t *testing.T) {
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

func TestTextThatIsNoJSONIsNoEnvelope(t *testing.T) {
	t.Parallel()
	var codec licensing.EnvelopeCodec
	if _, err := codec.DecodeEnvelope("not json"); err == nil {
		t.Fatal("DecodeEnvelope() returned nil error")
	}
}
