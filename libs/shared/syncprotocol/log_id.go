package syncprotocol

// GetCatalogLogID returns the id of the catalog of the account in a revoke boundary.
func GetCatalogLogID() []byte { return []byte{0x01} }

// GetShareLogID returns the id of the log of a share root in a revoke boundary: 0x02 and the bytes of the root id.
func GetShareLogID(shareRootID []byte) []byte {
	return append([]byte{0x02}, shareRootID...)
}
