package syncformat

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"

	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/share"
)

const (
	vaultMetaLabel   = "numen-sync/meta/v1"
	shareMetaLabel   = "numen-sync/share-meta/v1"
	bodyLabel        = "numen-sync/share-body/v1"
	previousKeyLabel = "numen-sync/share-prevkey/v1"
	ownerStateLabel  = "numen-sync/share-owner-state/v1"
)

func getVaultMetaContext(vaultID, fileID []byte) []byte {
	return bytes.Join([][]byte{[]byte(vaultMetaLabel), vaultID, fileID}, nil)
}

func getShareMetaContext(shareID, fileID []byte, epoch uint32) []byte {
	return bytes.Join([][]byte{[]byte(shareMetaLabel), shareID, fileID, binary.BigEndian.AppendUint32(nil, epoch)}, nil)
}

func encodeMeta(meta note.Meta) ([]byte, error) {
	plain, err := json.Marshal(metaRecord{Path: meta.Path, Size: meta.Size, MTime: meta.MTime, Hash: meta.Hash, Key: meta.Key, Kind: meta.Kind})
	// gomutants:disable-next-line BRANCH_IF reason="metaRecord holds only string, int64, and []byte fields so json.Marshal cannot fail"
	if err != nil {
		// gomutants:disable-next-line reason="unreachable because json.Marshal on metaRecord cannot fail"
		return nil, fmt.Errorf("encode the metadata: %w", err)
	}
	return pad(plain), nil
}

func decodeMeta(plain []byte) (note.Meta, error) {
	var record metaRecord
	if err := json.Unmarshal(plain, &record); err != nil {
		return note.Meta{}, err
	}
	return note.Meta{Path: record.Path, Size: record.Size, MTime: record.MTime, Hash: record.Hash, Key: record.Key, Kind: record.Kind}, nil
}

// SealVaultMeta returns the sealed metadata: one byte of version, a random nonce and the JSON sealed under the vault
// key, bound to the vault and the file. The JSON is padded with spaces to a multiple of 64 bytes.
func (Format) SealVaultMeta(random io.Reader, vaultKey [32]byte, vaultID, fileID []byte, meta note.Meta) ([]byte, error) {
	plain, err := encodeMeta(meta)
	if err != nil {
		return nil, err
	}
	return seal(random, vaultKey, getVaultMetaContext(vaultID, fileID), plain)
}

// OpenVaultMeta opens what SealVaultMeta sealed. Any other key, vault or file is note.ErrCannotOpenMeta.
func (Format) OpenVaultMeta(vaultKey [32]byte, vaultID, fileID, sealed []byte) (note.Meta, error) {
	plain, err := open(vaultKey, getVaultMetaContext(vaultID, fileID), sealed)
	if err != nil {
		return note.Meta{}, note.ErrCannotOpenMeta
	}
	meta, err := decodeMeta(plain)
	if err != nil {
		return note.Meta{}, note.ErrCannotOpenMeta
	}
	return meta, nil
}

// SealShareMeta returns the metadata of a file under a share sealed with the key of the epoch, bound to the share, the
// file and the epoch. The path in meta is relative to the shared folder. The JSON is padded with spaces to a multiple
// of 64 bytes, as the metadata of an ordinary file is.
func (Format) SealShareMeta(random io.Reader, key [32]byte, shareID, fileID []byte, epoch uint32, meta note.Meta) ([]byte, error) {
	plain, err := encodeMeta(meta)
	if err != nil {
		return nil, err
	}
	return seal(random, key, getShareMetaContext(shareID, fileID, epoch), plain)
}

// OpenShareMeta opens what SealShareMeta sealed. Any other key, share, file or epoch is share.ErrCannotOpen.
func (Format) OpenShareMeta(key [32]byte, shareID, fileID []byte, epoch uint32, sealed []byte) (note.Meta, error) {
	plain, err := open(key, getShareMetaContext(shareID, fileID, epoch), sealed)
	if err != nil {
		return note.Meta{}, share.ErrCannotOpen
	}
	meta, err := decodeMeta(plain)
	if err != nil {
		return note.Meta{}, share.ErrCannotOpen
	}
	return meta, nil
}

func getBodyContext(shareID []byte, epoch uint32) []byte {
	return bytes.Join([][]byte{[]byte(bodyLabel), shareID, binary.BigEndian.AppendUint32(nil, epoch)}, nil)
}

// SealBody seals the name a share is given under the key of its epoch; it opens only for the same share and epoch.
func (Format) SealBody(random io.Reader, key [32]byte, shareID []byte, epoch uint32, body share.Body) ([]byte, error) {
	plain, err := json.Marshal(bodyRecord{Name: body.Name})
	// gomutants:disable-next-line BRANCH_IF reason="bodyRecord holds only a string field so json.Marshal cannot fail"
	if err != nil {
		// gomutants:disable-next-line reason="unreachable because json.Marshal on bodyRecord cannot fail"
		return nil, fmt.Errorf("encode the share body: %w", err)
	}
	return seal(random, key, getBodyContext(shareID, epoch), plain)
}

// OpenBody opens what SealBody sealed. Any other key, share or epoch is share.ErrCannotOpen.
func (Format) OpenBody(key [32]byte, shareID []byte, epoch uint32, sealed []byte) (share.Body, error) {
	plain, err := open(key, getBodyContext(shareID, epoch), sealed)
	if err != nil {
		return share.Body{Name: ""}, share.ErrCannotOpen
	}
	var record bodyRecord
	if err := json.Unmarshal(plain, &record); err != nil {
		return share.Body{Name: ""}, share.ErrCannotOpen
	}
	return share.Body{Name: record.Name}, nil
}

func getPreviousKeyContext(shareID []byte, epoch uint32) []byte {
	return bytes.Join([][]byte{[]byte(previousKeyLabel), shareID, binary.BigEndian.AppendUint32(nil, epoch-1)}, nil)
}

// SealPreviousKey seals the key of epoch-1 under the key of the epoch, as the prev_key_seal of an entry carries it.
func (Format) SealPreviousKey(random io.Reader, newer, older [32]byte, shareID []byte, epoch uint32) ([]byte, error) {
	if epoch == 0 {
		return nil, errFirstEpoch
	}
	return seal(random, newer, getPreviousKeyContext(shareID, epoch), older[:])
}

// OpenPreviousKey opens what SealPreviousKey sealed. Any other key, share or epoch is share.ErrCannotOpen.
func (Format) OpenPreviousKey(newer [32]byte, shareID []byte, epoch uint32, sealed []byte) ([32]byte, error) {
	if epoch == 0 {
		return [32]byte{}, errFirstEpoch
	}
	plain, err := open(newer, getPreviousKeyContext(shareID, epoch), sealed)
	if err != nil || len(plain) != len(newer) {
		return [32]byte{}, share.ErrCannotOpen
	}
	return [32]byte(plain), nil
}
