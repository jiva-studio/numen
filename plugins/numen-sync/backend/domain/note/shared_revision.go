package note

// SharedRevision is a change visible to a share's readers.
type SharedRevision struct {
	Stored   *StoredRevision
	MetaHash []byte
	HasLeft  bool
}

// SharePage is a page of changes visible to a reader. IsReset says the cursor is older than the deletion records the
// server keeps, so the reader lists the share again from seq 0.
type SharePage struct {
	Changes []*SharedRevision
	NextSeq uint64
	HasMore bool
	IsReset bool
}

// ShareRevisionFormat supplies the signed form of a revision served to a reader.
type ShareRevisionFormat interface {
	CheckShareRevision(change *SharedRevision) error
	GetShareRevisionID(rev *Revision, metaHash [32]byte) [32]byte
	GetShareRevisionMessage(rev *Revision, metaHash [32]byte) []byte
	CheckPage(pages int, since, next uint64, hasMore bool) error
	VerifySignature(key, signature, message []byte) bool
}
