package plugin

// PrivateStoreMarker reserves a plugin's folder for the plugin's own use.
const PrivateStoreMarker = "numen.private"

// DataSize is how many files a plugin's folder holds, and their bytes.
type DataSize struct {
	FileCount int
	ByteCount int64
}
