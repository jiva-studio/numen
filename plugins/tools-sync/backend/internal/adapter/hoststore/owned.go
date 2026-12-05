package hoststore

import (
	"context"

	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/share"
)

const ownedSharesFile = "owned-shares.json"

type ownedShareRecord struct {
	ShareRootID string `json:"shareRootId"`
	Version     uint64 `json:"version"`
	HeadID      []byte `json:"headId"`
	ChainHash   []byte `json:"chainHash"`
	Key         []byte `json:"key"`
	Sealed      []byte `json:"sealed"`
}

type ownedSharesDocument struct {
	Shares []ownedShareRecord `json:"shares"`
}

func toOwnedShareRecords(rows []share.OwnedShare) []ownedShareRecord {
	if rows == nil {
		return nil
	}
	records := make([]ownedShareRecord, len(rows))
	for i, row := range rows {
		records[i] = ownedShareRecord{ShareRootID: row.ShareRootID, Version: row.Version, HeadID: row.HeadID, ChainHash: row.ChainHash, Key: row.Key, Sealed: row.Sealed}
	}
	return records
}

func fromOwnedShareRecords(records []ownedShareRecord) []share.OwnedShare {
	if records == nil {
		return nil
	}
	rows := make([]share.OwnedShare, len(records))
	for i, record := range records {
		rows[i] = share.OwnedShare{ShareRootID: record.ShareRootID, Version: record.Version, HeadID: record.HeadID, ChainHash: record.ChainHash, Key: record.Key, Sealed: record.Sealed}
	}
	return rows
}

// ReadOwnedShares returns the cached state of each share of the account: of the copies in the vaults, the row of the
// highest version.
func (s *Account) ReadOwnedShares(ctx context.Context) ([]share.OwnedShare, error) {
	ids, err := s.state.listVaults(ctx)
	if err != nil {
		return nil, err
	}
	var rows []share.OwnedShare
	for _, id := range ids {
		var document ownedSharesDocument
		if _, err := s.state.read(ctx, id, ownedSharesFile, &document); err != nil {
			return nil, err
		}
		rows = mergeOwnedShares(rows, fromOwnedShareRecords(document.Shares))
	}
	return rows, nil
}

// WriteOwnedShares writes the rows into the copy in every vault. A row of a share no row names stays, and a row is not
// replaced by one of a lower version, so two passes that write at once both keep what they followed.
func (s *Account) WriteOwnedShares(ctx context.Context, rows []share.OwnedShare) error {
	s.state.owned.Lock()
	defer s.state.owned.Unlock()
	stored, err := s.ReadOwnedShares(ctx)
	if err != nil {
		return err
	}
	ids, err := s.state.listVaults(ctx)
	if err != nil {
		return err
	}
	document := ownedSharesDocument{Shares: toOwnedShareRecords(mergeOwnedShares(stored, rows))}
	kept := 0
	for _, id := range ids {
		isKept, err := s.state.writeCopy(ctx, id, ownedSharesFile, document)
		if err != nil {
			return err
		}
		if isKept {
			kept++
		}
	}
	return checkAnyKept(kept)
}

func mergeOwnedShares(rows, newer []share.OwnedShare) []share.OwnedShare {
	merged := append([]share.OwnedShare(nil), rows...)
	for _, row := range newer {
		found := false
		for i := range merged {
			if merged[i].ShareRootID != row.ShareRootID {
				continue
			}
			found = true
			if row.Version >= merged[i].Version {
				merged[i] = row
			}
		}
		if !found {
			merged = append(merged, row)
		}
	}
	return merged
}
