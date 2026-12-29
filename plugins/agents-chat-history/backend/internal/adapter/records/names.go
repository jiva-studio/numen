package records

import (
	"strings"

	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/domain/conversation"
)

// The files of a chat. The manifest declares finishedPrefix files as data of the vault: a synced file is written by
// one device and has a complete turn, the name of a chat, or how long the chats are kept. The other files belong to one device.
const (
	catalogFile    = "catalog.json"
	finishedPrefix = "chat-"
	pendingPrefix  = "pending-"
	fileExt        = ".json"
	nameKey        = "name"
	retentionFile  = finishedPrefix + "retention" + fileExt
)

const idLength = 36

// chatFile is what the name of a file says. Key is the run of a turn, or nameKey.
type chatFile struct {
	chatID    string
	key       string
	isPending bool
}

func getFinishedName(chatID, key string) string { return finishedPrefix + chatID + "-" + key + fileExt }

func getPendingName(chatID, runID string) string {
	return pendingPrefix + chatID + "-" + runID + fileExt
}

func parseFileName(name string) (chatFile, bool) {
	rest, isPending := strings.CutPrefix(name, pendingPrefix)
	if !isPending {
		var isFinished bool
		if rest, isFinished = strings.CutPrefix(name, finishedPrefix); !isFinished {
			return chatFile{}, false
		}
	}
	rest, hasExt := strings.CutSuffix(rest, fileExt)
	if !hasExt || len(rest) < idLength+1 || rest[idLength] != '-' {
		return chatFile{}, false
	}
	found := chatFile{chatID: rest[:idLength], key: rest[idLength+1:], isPending: isPending}
	isName := !isPending && found.key == nameKey
	return found, conversation.IsID(found.chatID) && (isName || conversation.IsID(found.key))
}
