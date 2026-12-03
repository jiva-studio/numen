package syncprotocol

const (
	catalogLogTag byte = 0x01
	shareLogTag   byte = 0x02
)

// GetCatalogLogID returns the id of the catalog of the account in a revoke boundary.
func GetCatalogLogID() []byte { return []byte{catalogLogTag} }

// GetShareLogID prefixes the share root id with 0x02, which keeps every share log apart from the catalog.
func GetShareLogID(shareRootID []byte) []byte { return append([]byte{shareLogTag}, shareRootID...) }
