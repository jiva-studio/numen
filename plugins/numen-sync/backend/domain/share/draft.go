package share

import "github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"

// LogDraft is an entry of the share log before its place in the log, its bodies and its signature are set: the key of
// its epoch, the folder it names the share by, the change its owner body records and the seals that go beside it. A rotation
// carries the count of reader revokes its seals were made after, and whether every reader got its current box.
type LogDraft struct {
	Kind            LogKind
	Subject         []byte
	VaultID         []byte
	Epoch           uint32
	Key             [32]byte
	Folder          string
	Body            OwnerBody
	Seals           []*MemberSeal
	Previous        []byte
	ReaderRevokes   uint64
	HasCurrentBoxes bool
}

// FolderRef names the folder of a vault. Missing is what a change answers for a folder that is not shared.
type FolderRef struct {
	Vault   domain.VaultID
	Folder  string
	Missing error
}
