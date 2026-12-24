// Package collection defines the host's read path for plugin-owned text sources.
package collection

// Path is the authenticated endpoint used by the host to read a batch.
const Path = "/internal/collection/read"

// Locator identifies one source and the expected hash of its complete text.
type Locator struct {
	GroupID    string `json:"groupId"`
	SourceID   string `json:"sourceId"`
	Generation uint64 `json:"generation"`
	Hash       string `json:"hash"`
}

// ReadRequest addresses one batch within the authenticated vault.
type ReadRequest struct {
	VaultID  string    `json:"vaultId"`
	Locators []Locator `json:"locators"`
}

// Source carries the complete text and its current display metadata.
type Source struct {
	Text      string `json:"text"`
	Title     string `json:"title"`
	Author    string `json:"author"`
	WrittenAt int64  `json:"writtenAt"`
	Ordinal   int    `json:"ordinal"`
	RunID     string `json:"runId"`
}

// ReadResponse contains one source per locator, in request order.
type ReadResponse struct {
	Sources []Source `json:"sources"`
}
