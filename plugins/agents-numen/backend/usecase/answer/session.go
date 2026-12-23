package answer

import (
	"crypto/sha256"
	"encoding/hex"
)

func getSessionID(conversationID string) string {
	if conversationID == "" {
		return ""
	}
	// The windows name a conversation with a random UUID, so its digest traces to nothing, and it stays the same
	// when the plugin stops as idle and starts again.
	digest := sha256.Sum256([]byte("md.numen.agents.numen/session:" + conversationID))
	return hex.EncodeToString(digest[:])
}
