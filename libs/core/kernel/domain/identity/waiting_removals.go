package identity

import (
	"encoding/base64"
	"strconv"
	"strings"
)

const (
	maxStoredReason       = 200
	removalSeparator      = ";"
	removalFieldSeparator = ":"
	removalFieldCount     = 3
)

// WaitingRemoval is a device the person removed that the server still lists: its signing key and how far the revoke went. A revoke
// that ended without the server taking it has the progress RevokeFailed and its reason.
type WaitingRemoval struct {
	Device        []byte
	Progress      RevokeProgress
	FailureReason string
}

// WaitingRemovals are the removals asked for on one device, in the order they go to the server. Device is the signing key of that
// device: the removals belong to its identity alone.
type WaitingRemovals struct {
	Device   []byte
	Removals []WaitingRemoval
}

// Encode returns the text ParseWaitingRemovals reads. A reason over 200 bytes is cut.
func (w WaitingRemovals) Encode() string {
	parts := make([]string, 0, len(w.Removals)+1)
	parts = append(parts, encodeRemovalField(w.Device))
	for _, removal := range w.Removals {
		parts = append(parts, strings.Join([]string{
			encodeRemovalField(removal.Device),
			strconv.Itoa(int(removal.Progress)),
			encodeRemovalField([]byte(cutReason(removal.FailureReason))),
		}, removalFieldSeparator))
	}
	return strings.Join(parts, removalSeparator)
}

// ParseWaitingRemovals reads the text of Encode, and returns false for any other text.
func ParseWaitingRemovals(text string) (WaitingRemovals, bool) {
	parts := strings.Split(text, removalSeparator)
	device, isRead := decodeRemovalField(parts[0])
	if !isRead || len(device) == 0 {
		return WaitingRemovals{}, false
	}
	parsed := WaitingRemovals{Device: device, Removals: make([]WaitingRemoval, 0, len(parts)-1)}
	for _, part := range parts[1:] {
		removal, isRead := parseWaitingRemoval(part)
		if !isRead {
			return WaitingRemovals{}, false
		}
		parsed.Removals = append(parsed.Removals, removal)
	}
	return parsed, true
}

func parseWaitingRemoval(text string) (WaitingRemoval, bool) {
	fields := strings.Split(text, removalFieldSeparator)
	if len(fields) != removalFieldCount {
		return WaitingRemoval{}, false
	}
	device, isDeviceRead := decodeRemovalField(fields[0])
	reason, isReasonRead := decodeRemovalField(fields[2])
	progress, err := strconv.Atoi(fields[1])
	if !isDeviceRead || !isReasonRead || len(device) == 0 || err != nil || progress < 0 || progress > int(RevokeFailed) {
		return WaitingRemoval{}, false
	}
	return WaitingRemoval{Device: device, Progress: RevokeProgress(progress), FailureReason: string(reason)}, true
}

func cutReason(reason string) string {
	if len(reason) <= maxStoredReason {
		return reason
	}
	return strings.ToValidUTF8(reason[:maxStoredReason], "")
}

func encodeRemovalField(value []byte) string { return base64.RawURLEncoding.EncodeToString(value) }

func decodeRemovalField(text string) ([]byte, bool) {
	value, err := base64.RawURLEncoding.DecodeString(text)
	return value, err == nil
}
