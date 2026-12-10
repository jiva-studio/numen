package syncprotocol

import (
	"bytes"
	"errors"
	"fmt"

	syncv1 "github.com/jiva-studio/numen/libs/shared/syncprotocol/gen/numen/sync/v1"
)

const (
	maxSealedSize     = 256
	keyCommitmentSize = 32
)

// ErrInvalidShareLogEntry means a share log entry, or the seals beside it, have a shape or a size the protocol does
// not allow.
var ErrInvalidShareLogEntry = errors.New("the share log entry is invalid")

// CheckShareLogEntry checks the shape, the kind rules and the sizes of a share log entry, not its signature or its
// place in the log.
func CheckShareLogEntry(entry *syncv1.ShareLogEntry) error {
	if entry == nil {
		return fmt.Errorf("%w: it is missing", ErrInvalidShareLogEntry)
	}
	if entry.GetVersion() == 0 {
		return fmt.Errorf("%w: version is 0", ErrInvalidShareLogEntry)
	}
	if err := checkShareLogSizes(entry); err != nil {
		return err
	}
	return checkShareLogKind(entry)
}

// CheckShareLogAppend is CheckShareLogEntry for the entry of an append and checks the seals beside it: one for the
// subject of ADD_READER, at most MaxShareReaders for REMOVE_READER and ROTATE, none for the other kinds.
func CheckShareLogAppend(request *syncv1.AppendShareLogEntryRequest) error {
	if err := CheckShareLogEntry(request.GetEntry()); err != nil {
		return err
	}
	if err := checkShareSeals(request.GetSeals()); err != nil {
		return err
	}
	if problem := getShareSealProblem(request.GetEntry(), request.GetSeals()); problem != "" {
		return fmt.Errorf("%w: %s", ErrInvalidShareLogEntry, problem)
	}
	return nil
}

func checkShareSeals(seals []*syncv1.ShareSeal) error {
	for _, seal := range seals {
		if len(seal.GetReaderRootSignKey()) != signKeySize {
			return fmt.Errorf("%w: reader_root_sign_key has %d bytes", ErrInvalidShareLogEntry, len(seal.GetReaderRootSignKey()))
		}
		if len(seal.GetSealed()) == 0 || len(seal.GetSealed()) > maxSealedSize {
			return fmt.Errorf("%w: sealed has %d bytes", ErrInvalidShareLogEntry, len(seal.GetSealed()))
		}
	}
	return nil
}

func getShareSealProblem(entry *syncv1.ShareLogEntry, seals []*syncv1.ShareSeal) string {
	switch entry.GetKind() {
	case syncv1.ShareLogKind_SHARE_LOG_KIND_ADD_READER:
		if len(seals) != 1 {
			return "an add entry has one seal"
		}
		if !bytes.Equal(seals[0].GetReaderRootSignKey(), entry.GetSubjectRootSignKey()) {
			return "the seal of an add entry is for another reader"
		}
	case syncv1.ShareLogKind_SHARE_LOG_KIND_REMOVE_READER, syncv1.ShareLogKind_SHARE_LOG_KIND_ROTATE:
		if len(seals) > MaxShareReaders {
			return fmt.Sprintf("%d seals, at most %d", len(seals), MaxShareReaders)
		}
	default:
		if len(seals) != 0 {
			return "this entry has no seal"
		}
	}
	return ""
}

func checkShareLogSizes(entry *syncv1.ShareLogEntry) error {
	previous := []int{hashSize}
	if entry.GetVersion() == 1 {
		previous = []int{0}
	}
	if limit := getMaxEncOwnerBody(entry.GetKind()); len(entry.GetEncOwnerBody()) > limit {
		return fmt.Errorf("%w: enc_owner_body has %d bytes, at most %d", ErrInvalidShareLogEntry, len(entry.GetEncOwnerBody()), limit)
	}
	if len(entry.GetEncShareBody()) > MaxEncShareBody {
		return fmt.Errorf("%w: enc_share_body has %d bytes", ErrInvalidShareLogEntry, len(entry.GetEncShareBody()))
	}
	return checkSizes(ErrInvalidShareLogEntry, []sizedField{
		{"share_root_id", entry.GetShareRootId(), []int{idSize}},
		{"prev_hash", entry.GetPrevHash(), previous},
		{fieldVaultID, entry.GetVaultId(), []int{0, idSize}},
		{"subject_root_sign_key", entry.GetSubjectRootSignKey(), []int{0, signKeySize}},
		{"key_commitment", entry.GetKeyCommitment(), []int{0, keyCommitmentSize}},
		{fieldAuthorDeviceSignKey, entry.GetAuthorDeviceSignKey(), []int{signKeySize}},
		{fieldSignature, entry.GetSignature(), []int{signatureSize}},
	})
}

func getMaxEncOwnerBody(kind syncv1.ShareLogKind) int {
	if kind == syncv1.ShareLogKind_SHARE_LOG_KIND_CREATE || kind == syncv1.ShareLogKind_SHARE_LOG_KIND_UPDATE {
		return MaxEncSize
	}
	return MaxEncMemberOwnerBody
}

func checkShareLogKind(entry *syncv1.ShareLogEntry) error {
	kind := entry.GetKind()
	if kind < syncv1.ShareLogKind_SHARE_LOG_KIND_CREATE || kind > syncv1.ShareLogKind_SHARE_LOG_KIND_CLOSE {
		return fmt.Errorf("%w: kind is %d", ErrInvalidShareLogEntry, kind)
	}
	if problem := getShareLogFieldProblem(entry); problem != "" {
		return fmt.Errorf("%w: %s", ErrInvalidShareLogEntry, problem)
	}
	if problem := getShareLogEpochProblem(entry); problem != "" {
		return fmt.Errorf("%w: %s", ErrInvalidShareLogEntry, problem)
	}
	return nil
}

func getShareLogFieldProblem(entry *syncv1.ShareLogEntry) string {
	kind := entry.GetKind()
	isCreate := kind == syncv1.ShareLogKind_SHARE_LOG_KIND_CREATE
	hasSubjectKind := kind == syncv1.ShareLogKind_SHARE_LOG_KIND_ADD_READER || kind == syncv1.ShareLogKind_SHARE_LOG_KIND_REMOVE_READER
	switch {
	case isCreate != (entry.GetVersion() == 1):
		return "only a create entry is version 1"
	case isCreate != (len(entry.GetVaultId()) != 0):
		return "only a create entry has vault_id"
	case hasSubjectKind != (len(entry.GetSubjectRootSignKey()) != 0):
		return "only an add or remove entry has a subject"
	default:
		return ""
	}
}

func getShareLogEpochProblem(entry *syncv1.ShareLogEntry) string {
	kind := entry.GetKind()
	isCreate := kind == syncv1.ShareLogKind_SHARE_LOG_KIND_CREATE
	startsEpoch := kind == syncv1.ShareLogKind_SHARE_LOG_KIND_REMOVE_READER || kind == syncv1.ShareLogKind_SHARE_LOG_KIND_ROTATE
	switch {
	case startsEpoch != (len(entry.GetPrevKeySeal()) != 0):
		return "only an entry that starts an epoch has prev_key_seal"
	case (isCreate || startsEpoch) != (len(entry.GetKeyCommitment()) != 0):
		return "only an entry that sets a key has key_commitment"
	case (isCreate && entry.GetEpoch() != 0) || (startsEpoch && entry.GetEpoch() < 1):
		return "epoch does not fit the kind"
	default:
		return ""
	}
}

// CheckShareRevision is CheckRevision for a change served to a reader: enc_meta may be empty when the file left, and
// the hash of enc_meta is required.
func CheckShareRevision(change *syncv1.ShareChange) error {
	if change == nil || change.GetChange() == nil {
		return fmt.Errorf("%w: it is missing", ErrInvalidRevision)
	}
	if len(change.GetEncMetaHash()) != hashSize {
		return fmt.Errorf("%w: enc_meta_hash has %d bytes", ErrInvalidRevision, len(change.GetEncMetaHash()))
	}
	if change.GetLeft() {
		return checkRevisionShape(change.GetChange().GetRevision())
	}
	return CheckRevision(change.GetChange().GetRevision())
}

// ErrInvalidReaderChainsRequest means a request for the chains of the readers of a share has a shape the protocol
// does not allow.
var ErrInvalidReaderChainsRequest = errors.New("the request for the chains of the readers is invalid")

// CheckShareReaderChainsRequest checks the share root id and the keys: 1 to MaxShareReaderChains distinct keys of 32
// bytes.
func CheckShareReaderChainsRequest(request *syncv1.GetShareReaderChainsRequest) error {
	if len(request.GetShareRootId()) != idSize {
		return fmt.Errorf("%w: share_root_id has %d bytes", ErrInvalidReaderChainsRequest, len(request.GetShareRootId()))
	}
	keys := request.GetReaderRootSignKeys()
	if len(keys) == 0 || len(keys) > MaxShareReaderChains {
		return fmt.Errorf("%w: %d keys, want 1 to %d", ErrInvalidReaderChainsRequest, len(keys), MaxShareReaderChains)
	}
	seen := make(map[string]bool, len(keys))
	for _, key := range keys {
		if len(key) != signKeySize {
			return fmt.Errorf("%w: a key has %d bytes", ErrInvalidReaderChainsRequest, len(key))
		}
		if seen[string(key)] {
			return fmt.Errorf("%w: a key is named twice", ErrInvalidReaderChainsRequest)
		}
		seen[string(key)] = true
	}
	return nil
}
