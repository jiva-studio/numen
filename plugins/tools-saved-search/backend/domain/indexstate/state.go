// Package indexstate describes the indexed sources of one vault.
package indexstate

// File is the path and content hash of an indexed file.
type File struct {
	Path string
	Hash string
}

// State records the last applied event before Follow advances the cursor.
type State struct {
	FeedID    string
	Seq       int64
	Recipe    string
	Reranking string
	Files     map[int64]File
}
