package licensing

import (
	"encoding/json"
	"strings"
	"time"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/license"
)

// EnvelopeCodec writes a license envelope as the JSON object the key store holds under license/<id>, and
// reads it back.
type EnvelopeCodec struct{}

type envelopeRecord struct {
	Key                string `json:"key"`
	KeyHint            string `json:"keyHint"`
	Provider           string `json:"provider"`
	InstanceID         string `json:"instanceId,omitempty"`
	InstanceName       string `json:"instanceName,omitempty"`
	MachineFingerprint string `json:"machineFingerprint"`
	Status             string `json:"status"`
	ExpiresAt          string `json:"expiresAt,omitempty"`
	VerifiedAt         string `json:"verifiedAt,omitempty"`
	LastSeenAt         string `json:"lastSeenAt,omitempty"`
}

// EncodeEnvelope returns the JSON of the envelope.
func (EnvelopeCodec) EncodeEnvelope(env license.Envelope) (string, error) {
	raw, err := json.Marshal(envelopeRecord{
		Key:                env.Key,
		KeyHint:            env.KeyHint,
		Provider:           env.Provider,
		InstanceID:         env.InstanceID,
		InstanceName:       env.InstanceName,
		MachineFingerprint: env.MachineFingerprint,
		Status:             string(env.Status),
		ExpiresAt:          formatTime(env.ExpiresAt),
		VerifiedAt:         formatTime(env.VerifiedAt),
		LastSeenAt:         formatTime(env.LastSeenAt),
	})
	if err != nil {
		return "", err
	}
	return string(raw), nil
}

// DecodeEnvelope returns the envelope the JSON holds, or the reason it is no envelope.
func (EnvelopeCodec) DecodeEnvelope(raw string) (license.Envelope, error) {
	var record envelopeRecord
	if err := json.Unmarshal([]byte(raw), &record); err != nil {
		return license.Envelope{}, err
	}
	return license.Envelope{
		Key:                record.Key,
		KeyHint:            record.KeyHint,
		Provider:           record.Provider,
		InstanceID:         record.InstanceID,
		InstanceName:       record.InstanceName,
		MachineFingerprint: record.MachineFingerprint,
		Status:             license.Status(record.Status),
		ExpiresAt:          parseTime(record.ExpiresAt),
		VerifiedAt:         parseTime(record.VerifiedAt),
		LastSeenAt:         parseTime(record.LastSeenAt),
	}, nil
}

func formatTime(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.UTC().Format(time.RFC3339)
}

func parseTime(raw string) time.Time {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return time.Time{}
	}
	t, err := time.Parse(time.RFC3339, trimmed)
	if err != nil {
		t, err = time.Parse(time.RFC3339Nano, trimmed)
		if err != nil {
			return time.Time{}
		}
	}
	return t.UTC()
}
