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
	return ports.Locator{ChatID: value.GroupID, SourceID: value.SourceID, Generation: value.Generation, Hash: hash}, true
}

func WriteSource(value ports.SourceText) collection.Source {
	return collection.Source{Text: value.Text, Title: value.Title, Author: value.Author, WrittenAt: value.At.UnixNano(),
		Ordinal: value.Ordinal, RunID: value.RunID}
}
