package ports

import "io"

// BlobSealer seals a whole file for storage on the sync server.
type BlobSealer interface {
	Seal(random io.Reader, key [32]byte, fileID [16]byte, plain []byte, isCompressible bool) ([]byte, error)
}

// BlobEncoder seals whole files and generates stored ranges of multipart uploads.
type BlobEncoder interface {
	BlobSealer
	GenerateSalt(random io.Reader) ([16]byte, error)
	NewSealer(key [32]byte, fileID, salt [16]byte, plainSize int64) (StoredBlob, error)
}

// StoredBlob gives the size and byte ranges of a sealed file.
type StoredBlob interface {
	GetStoredSize() int64
	ReadStoredAt(p []byte, offset int64, plain io.ReaderAt) (int, error)
}

// BlobOpener opens a whole sealed file.
type BlobOpener interface {
	Open(key [32]byte, fileID [16]byte, blob []byte) ([]byte, error)
}

// BlobDecoder opens whole files and opens or resumes streamed downloads.
type BlobDecoder interface {
	BlobOpener
	OpenStream(key [32]byte, fileID [16]byte, stored io.Reader) (PlainBlob, error)
	OpenStreamFrom(key [32]byte, fileID [16]byte, header []byte, nextChunk uint64, plainSize int64, stored io.Reader) (PlainBlob, error)
	GetBlobOffsets(header []byte, nextChunk uint64) (stored, plain int64, isValid bool)
}

// PlainBlob reads verified payload and reports the position a download can resume from.
type PlainBlob interface {
	io.Reader
	GetHeader() []byte
	GetChunkIndex() uint64
	IsAtChunkBoundary() bool
	SetStoredSink(sink io.Writer)
}
