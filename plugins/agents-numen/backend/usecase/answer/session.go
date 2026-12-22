package answer

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
)

// getSessionID names the conversation for the service of the model. The windows name a conversation with a random
// UUID, so its digest traces to nothing, and it stays the same when the plugin stops as idle and starts again. A
// task of no conversation gets a random one.
func getSessionID(conversationID string) string {
	if conversationID == "" {
		return rand.Text()
	}
	digest := sha256.Sum256([]byte("md.numen.agents.numen/session:" + conversationID))
	return hex.EncodeToString(digest[:])
}
