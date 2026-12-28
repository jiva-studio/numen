package link

import (
	"errors"
	"fmt"
	"strconv"

	"github.com/jiva-studio/numen/plugins/tools-media-importer/backend/domain/address"
	"github.com/jiva-studio/numen/plugins/tools-media-importer/backend/domain/fetch"
)

// PathTakenError is a file at the path of the link note of an address that is not that note.
type PathTakenError struct {
	Path    string
	Address address.URL
}

func (e *PathTakenError) Error() string {
	return fmt.Sprintf("%s already exists and is not the link note of %s", e.Path, e.Address)
}

// extensionError is a copy in a file no window plays.
type extensionError struct {
	extension string
}

func (e *extensionError) Error() string {
	return fmt.Sprintf("a copy in a %q file is not played", e.extension)
}

func describeFailure(err error) (key string, params map[string]string) {
	if _, isUntrusted := errors.AsType[*fetch.CertificateError](err); isUntrusted {
		return "error.untrustedCertificate", nil
	}
	if unplayable, isUnplayable := errors.AsType[*extensionError](err); isUnplayable {
		return "error.notPlayed", map[string]string{"extension": unplayable.extension}
	}
	if large, isLarge := errors.AsType[*fetch.SizeError](err); isLarge {
		return "error.tooLargeBytes", map[string]string{"bytes": strconv.FormatInt(large.Bytes, 10)}
	}
	if refused, isRefused := errors.AsType[*fetch.StatusError](err); isRefused {
		return "error.siteAnswered", map[string]string{"address": refused.Address, "status": refused.Status}
	}
	if lost, isLost := errors.AsType[*fetch.ConnectionError](err); isLost {
		return getConnectionKey(lost), map[string]string{"address": lost.Address}
	}
	switch {
	case errors.Is(err, ErrTooLarge):
		return "error.tooLarge", nil
	case errors.Is(err, fetch.ErrNothingDownloaded):
		return "error.nothingPublished", nil
	}
	return "error.notDownloaded", nil
}

func getConnectionKey(lost *fetch.ConnectionError) string {
	if errors.Is(lost, fetch.ErrNotPublic) {
		return "error.addressNotPublic"
	}
	return "error.siteUnreachable"
}
