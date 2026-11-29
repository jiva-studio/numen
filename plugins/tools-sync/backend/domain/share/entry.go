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

// ReaderSeal carries a share key encrypted for a reader.
type ReaderSeal struct {
	ReaderKey []byte
	Sealed    []byte
}

// LogEntry records a signed change to a share.
type LogEntry struct {
	ShareRootID []byte
	VaultID     []byte
	PrevHash    []byte
	SubjectKey  []byte
	AuthorKey   []byte
	Version     uint64
	Epoch       uint32
	Kind        LogKind
	OwnerBody   []byte
	ShareBody   []byte
	PrevKeySeal []byte
	Seals       []*ReaderSeal
	Signature   []byte
}

func (e *LogEntry) getVersion() uint64 {
	if e == nil {
		return 0
	}
	return e.Version
}

// Summary identifies the current head of an owned share.
type Summary struct {
	ShareRootID []byte
	VaultID     []byte
	HeadVersion uint64
	Epoch       uint32
	IsClosed    bool
}

// LogFormat describes the signed representation of a share log entry.
type LogFormat interface {
	CheckEntry(entry *LogEntry) error
	GetEntryID(entry *LogEntry) [32]byte
	GetEntryMessage(entry *LogEntry) []byte
	VerifySignature(key, signature, message []byte) bool
}
