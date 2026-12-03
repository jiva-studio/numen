package syncprotocol

// GetCatalogLogID returns the id of the catalog of the account in a revoke boundary.
func GetCatalogLogID() []byte { return []byte{0x01} }

// GetShareLogID puts 0x02 before the root id, so no share log has the id of the catalog.
func GetShareLogID(shareRootID []byte) []byte {
	return append([]byte{0x02}, shareRootID...)
}
