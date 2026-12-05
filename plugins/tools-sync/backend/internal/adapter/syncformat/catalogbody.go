package syncformat

import (
	"encoding/json"
	"fmt"

	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/vaultlink"
)

// CatalogBodies encodes and reads the body an entry of the catalog seals.
type CatalogBodies struct{}

// NewCatalogBodies returns the codec of the bodies of the catalog.
func NewCatalogBodies() CatalogBodies { return CatalogBodies{} }

// EncodeCatalogBody returns the JSON of the body.
func (CatalogBodies) EncodeCatalogBody(body vaultlink.CatalogBody) ([]byte, error) {
	raw, err := json.Marshal(catalogBodyRecord{
		LocalID: body.LocalID, Name: body.Name, Key: body.Key, Keys: mapSlice(body.Keys, toVaultKeyRecord), Removed: body.Removed,
	})
	if err != nil {
		return nil, fmt.Errorf("encode the body of a catalog entry: %w", err)
	}
	return raw, nil
}

// ParseCatalogBody reads the JSON of a body.
func (CatalogBodies) ParseCatalogBody(raw []byte) (vaultlink.CatalogBody, error) {
	var record catalogBodyRecord
	if err := json.Unmarshal(raw, &record); err != nil {
		return vaultlink.CatalogBody{}, fmt.Errorf("read the body of a catalog entry: %w", err)
	}
	return vaultlink.CatalogBody{
		LocalID: record.LocalID, Name: record.Name, Key: record.Key, Keys: mapSlice(record.Keys, fromVaultKeyRecord), Removed: record.Removed,
	}, nil
}

func toVaultKeyRecord(key vaultlink.VaultKey) vaultKeyRecord {
	return vaultKeyRecord{Epoch: key.Epoch, Key: key.Key}
}

func fromVaultKeyRecord(record vaultKeyRecord) vaultlink.VaultKey {
	return vaultlink.VaultKey{Epoch: record.Epoch, Key: record.Key}
}
