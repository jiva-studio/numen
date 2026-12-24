package answer

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"

	"github.com/jiva-studio/numen/plugins/agents-numen/backend/conversation"
)

func getSessionID(key conversation.TranscriptKey) string {
	if key.ChatID == "" {
		return ""
	}
	conversationID := key.ChatID
	prefix := "md.numen.agents.numen/session:"
	if key.VaultID != "" {
		prefix = "md.numen.agents.numen/scoped-session:"
		conversationID = fmt.Sprintf("%q:%q:%d", key.VaultID, key.ChatID, key.Generation)
	}
	// The windows name a conversation with a random UUID, so its digest traces to nothing, and it stays the same
	// when the plugin stops as idle and starts again.
	digest := sha256.Sum256([]byte(prefix + conversationID))
	return hex.EncodeToString(digest[:])
}
