package note

import "errors"

var (
	// ErrNoBlob means the server has no blob for a revision a pull reads.
	ErrNoBlob = errors.New("the server has no blob for a revision")
	// ErrUnknownShare means the revision belongs to a share this device does not know.
	ErrUnknownShare = errors.New("the revision belongs to a share this device does not know")
	// ErrUnknownEpoch means the revision is sealed with a key epoch this device has not fetched.
	ErrUnknownEpoch = errors.New("the revision is sealed with a key epoch this device has not fetched")
)

// IsBlobFailure reports whether the server has no blob or a damaged blob for a revision.
func IsBlobFailure(err error) bool {
	return errors.Is(err, ErrNoBlob) || errors.Is(err, ErrCorruptBlob)
}
