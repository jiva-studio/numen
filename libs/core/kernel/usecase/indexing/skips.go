package indexing

// VectorSkips is the sources whose embedding a person canceled, with the number of chunks they hold. A
// source is skipped while its content hash is the one seen after the cancel; a change the vault reports for
// its path clears it.
type VectorSkips interface {
	// Add skips the source at the path until its content changes.
	Add(path string)
	// IsSkipped reports whether the source at the path is skipped for the content with the hash.
	IsSkipped(path, hash string) bool
	// Clear stops skipping the sources at the paths.
	Clear(paths []string)
	// ReadChunks returns how many chunks the skipped sources hold, and the generation of the set that number
	// belongs to.
	ReadChunks() (chunks int64, generation uint64)
	// SetChunks records how many chunks the skipped sources hold, unless the set changed since the generation.
	SetChunks(n int, generation uint64)
}

// TextSkips is the sources whose text indexing a person canceled, until they change.
type TextSkips interface {
	Add(path string)
	IsSkipped(path string) bool
	Clear(paths []string)
}
