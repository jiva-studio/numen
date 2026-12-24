// Package collection defines the host's read path for plugin-owned passages.
package collection

// Path is the authenticated endpoint used by the host to read a batch.
const Path = "/internal/collection/read"

// Locator identifies a byte range at one revision of a conversation.
type Locator struct {
	ChatID     string `json:"chatId"`
	Selector   string `json:"selector"`
	Generation uint64 `json:"generation"`
	Revision   uint64 `json:"revision"`
	Start      int    `json:"start"`
	Length     int    `json:"length"`
	Hash       string `json:"hash"`
}

// ReadRequest addresses one batch within the authenticated vault.
type ReadRequest struct {
	VaultID  string    `json:"vaultId"`
	Locators []Locator `json:"locators"`
}

// ReadResponse contains one passage per locator, in request order.
type ReadResponse struct {
	Passages []Passage `json:"passages"`
}

// Passage carries the current source revision and the starting UTF-16 offset in its selector.
type Passage struct {
	Text     string `json:"text"`
	Title    string `json:"title"`
	Revision uint64 `json:"revision"`
	Offset   int    `json:"offset"`
}
