package syncformat

import "time"

type metaRecord struct {
	Path  string `json:"path"`
	Size  int64  `json:"size"`
	MTime int64  `json:"mtime"`
	Hash  string `json:"hash"`
	Key   []byte `json:"key"`
	Kind  string `json:"kind"`
}

type bodyRecord struct {
	Name string `json:"name"`
}

type keyRecord struct {
	Epoch uint32 `json:"epoch"`
	Key   []byte `json:"key"`
}

type readerRecord struct {
	Root        []byte    `json:"root"`
	Box         []byte    `json:"box"`
	Label       string    `json:"label"`
	Fingerprint string    `json:"fingerprint"`
	AddedAt     time.Time `json:"addedAt,omitzero"`
	RemovedAt   time.Time `json:"removedAt,omitzero"`
}

type ownerBodyRecord struct {
	Folder       string        `json:"folder,omitempty"`
	Key          []byte        `json:"key,omitempty"`
	Reader       *readerRecord `json:"reader,omitempty"`
	AccountEpoch uint32        `json:"accountEpoch,omitempty"`
	At           time.Time     `json:"at"`
}

type positionRecord struct {
	VaultID         []byte         `json:"vaultId"`
	Version         uint64         `json:"version"`
	HeadID          [32]byte       `json:"headId"`
	Epoch           uint32         `json:"epoch"`
	Folder          string         `json:"folder"`
	Keys            []keyRecord    `json:"keys"`
	Readers         []readerRecord `json:"readers"`
	IsClosed        bool           `json:"isClosed"`
	KeyAccountEpoch uint32         `json:"keyAccountEpoch,omitempty"`
}

type messageRecord struct {
	Kind       string `json:"k"`
	Chain      []byte `json:"c,omitempty"`
	Name       string `json:"n,omitempty"`
	Invitation string `json:"i,omitempty"`
}

type linkRecord struct {
	Version     int    `json:"v"`
	Payload     string `json:"p"`
	Folder      string `json:"f"`
	Fingerprint string `json:"i"`
	ExpiresAt   int64  `json:"e"`
}

type vaultKeyRecord struct {
	Epoch uint32 `json:"epoch"`
	Key   []byte `json:"key"`
}

type catalogBodyRecord struct {
	LocalID string           `json:"localId"`
	Name    string           `json:"name"`
	Key     []byte           `json:"key"`
	Keys    []vaultKeyRecord `json:"keys"`
	Removed bool             `json:"removed,omitempty"`
}
