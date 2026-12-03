package syncprotocol

const (
	catalogLogTag byte = 0x01
	shareLogTag   byte = 0x02
)

// GetCatalogLogID returns the id of the catalog of the account in a revoke boundary.
func GetCatalogLogID() []byte { return []byte{catalogLogTag} }

// GetShareLogID returns the id of the log of a share root in a revoke boundary: 0x02 and the bytes of the share root id.
func GetShareLogID(shareRootID []byte) []byte { return append([]byte{shareLogTag}, shareRootID...) }
