package syncprotocol

import (
	"crypto/sha256"
	"encoding/binary"

	"github.com/jiva-studio/numen/libs/shared/netaddr/checkedint"
	syncv1 "github.com/jiva-studio/numen/libs/shared/syncprotocol/gen/numen/sync/v1"
)

const shareLogLabel = "numen-sync/share-log/v2"

// GetShareLogEntryMessage returns the bytes a device signs to append a share log entry: the label
// numen-sync/share-log/v2, a zero byte, share_root_id, vault_id, prev_hash, subject_root_sign_key and
// author_device_sign_key as a uvarint length and bytes, version (8 bytes), epoch (4 bytes) and kind (1 byte), the
// SHA-256 of enc_owner_body, enc_share_body and prev_key_seal as a length and bytes, and key_commitment as a length
// and bytes. The signature and the seals beside the entry are never part of it.
func GetShareLogEntryMessage(entry *syncv1.ShareLogEntry) []byte {
	message := append([]byte(shareLogLabel), 0)
	for _, field := range [][]byte{
		entry.GetShareRootId(), entry.GetVaultId(), entry.GetPrevHash(), entry.GetSubjectRootSignKey(), entry.GetAuthorDeviceSignKey(),
	} {
		message = appendField(message, field)
	}
	message = binary.BigEndian.AppendUint64(message, entry.GetVersion())
	message = binary.BigEndian.AppendUint32(message, entry.GetEpoch())
	message = append(message, checkedint.ClampByte(int(entry.GetKind())))
	for _, body := range [][]byte{entry.GetEncOwnerBody(), entry.GetEncShareBody(), entry.GetPrevKeySeal()} {
		sum := sha256.Sum256(body)
		message = appendField(message, sum[:])
	}
	return appendField(message, entry.GetKeyCommitment())
}

// GetShareLogEntryID returns the id of a share log entry: the SHA-256 of GetShareLogEntryMessage. The prev_hash of
// the next entry is this value.
func GetShareLogEntryID(entry *syncv1.ShareLogEntry) [32]byte {
	return sha256.Sum256(GetShareLogEntryMessage(entry))
}
