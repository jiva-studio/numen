package share

// PluginID is the identity scope of Sync shares and their managed vaults.
const PluginID = "md.numen.tools.sync"

// LogKind identifies an operation in the signed share log.
type LogKind int32

const (
	LogCreate       LogKind = 1
	LogAddReader    LogKind = 2
	LogRemoveReader LogKind = 3
	LogRotate       LogKind = 4
	LogUpdate       LogKind = 5
	LogClose        LogKind = 6
)

// MemberSeal carries the key of the epoch of an entry, sealed to one reader, beside the entry the owner appends.
type MemberSeal struct {
	ReaderKey []byte
	Sealed    []byte
}

// ReaderChains are the chains the server stores for the active readers of a share, by the hex of the root, and the count of device
// revokes of its readers that the server had recorded when it read them.
type ReaderChains struct {
	Chains        map[string][]byte
	ReaderRevokes uint64
}

// ReaderSeal is the seal the server keeps for a reader: the key of the epoch of the last entry, sealed to it.
type ReaderSeal struct {
	Epoch  uint32
	Sealed []byte
}

// LogPage is what a read of a share log returns: the entries after a version, the chain of the owner and, for an
// active reader, its seal.
type LogPage struct {
	Entries    []*LogEntry
	OwnerChain []byte
	Seal       *ReaderSeal
}

// LogEntry records a signed change to a share.
type LogEntry struct {
	ShareRootID   []byte
	VaultID       []byte
	PrevHash      []byte
	SubjectKey    []byte
	AuthorKey     []byte
	Version       uint64
	Epoch         uint32
	Kind          LogKind
	OwnerBody     []byte
	ShareBody     []byte
	PrevKeySeal   []byte
	KeyCommitment []byte
	Signature     []byte
}

func (e *LogEntry) getVersion() uint64 {
	if e == nil {
		return 0
	}
	return e.Version
}

// Summary identifies the current head of an owned share and its rotation mark.
type Summary struct {
	ShareRootID []byte
	VaultID     []byte
	HeadVersion uint64
	Epoch       uint32
	IsClosed    bool
	Rotation    RotationMark
}

// LogFormat describes the signed representation of a share log entry.
type LogFormat interface {
	CheckEntry(entry *LogEntry) error
	GetEntryID(entry *LogEntry) [32]byte
	GetEntryMessage(entry *LogEntry) []byte
	VerifySignature(key, signature, message []byte) bool
}
