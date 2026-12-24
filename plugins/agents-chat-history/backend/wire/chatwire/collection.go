package chatwire

import (
	"crypto/sha256"
	"encoding/hex"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/contracts/collection"
	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/ports"
)

func ReadLocator(value collection.Locator) (ports.Locator, bool) {
	var hash [sha256.Size]byte
	if len(value.Hash) != hex.EncodedLen(len(hash)) {
		return ports.Locator{}, false
	}
	if _, err := hex.Decode(hash[:], []byte(value.Hash)); err != nil || hex.EncodeToString(hash[:]) != value.Hash {
		return ports.Locator{}, false
	}
	return ports.Locator{ChatID: value.ChatID, Selector: value.Selector, Generation: value.Generation,
		Revision: value.Revision, Start: value.Start, Length: value.Length, Hash: hash}, true
}
