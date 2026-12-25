package answer

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/contracts/acp"
)

func getSessionID(task *acp.TaskRequest) string {
	if task.GetConversation() == "" {
		return ""
	}
	// The windows name a conversation with a random UUID, so its digest traces to nothing, and it stays the same
	// when the plugin stops as idle and starts again.
	digest := sha256.Sum256(fmt.Appendf(nil, "md.numen.agents.numen/session:%q:%q", task.GetVaultId(), task.GetConversation()))
	return hex.EncodeToString(digest[:])
}
