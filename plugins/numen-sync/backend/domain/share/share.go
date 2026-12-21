// Package share is what Numen Sync knows of a shared folder: the keys of its epochs, what is sealed under them, the
// codes two people exchange and the rule that keeps shared folders apart.
package share

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"strings"
	"unicode"

	"github.com/jiva-studio/numen/libs/shared/identity"
)

const (
	sealLabel        = "numen-sync/share-seal/v1"
	ownerBodyLabel   = "numen-sync/share-owner/v1"
	readerPrefix     = "numen-reader-1."
	invitationPrefix = "numen-share-1."
	idSize           = 16
	fingerprintSize  = 16
)

var (
	// ErrInsideShare means the folder is a shared folder or lies inside one.
	ErrInsideShare = errors.New("a folder inside a shared folder cannot be shared")
	// ErrHoldsShare means the folder holds a shared folder.
	ErrHoldsShare = errors.New("a folder that holds a shared folder cannot be shared")
	// ErrCannotOpen means sealed share data does not open with the key, the share, the file and the epoch given.
	ErrCannotOpen = errors.New("the shared data cannot be opened")
	// ErrBadCode means a reader code or an invitation does not parse.
	ErrBadCode = errors.New("this is not a reader code or an invitation")
	// ErrNoKey means the share has no key for its current epoch.
	ErrNoKey = errors.New("the share has no key for its epoch")
)

// Body is what a reader sees of a share before it has any file: the name of its vault.
type Body struct {
	Name string
}

// Invitation is what the owner gives a reader: the share, the fingerprint of the reader it is for and the chain of
// the owner.
type Invitation struct {
	ShareRootID       []byte
	ReaderFingerprint identity.Fingerprint
	OwnerChain        []byte
}

// NormalizeFolder returns the folder without the slashes around it; the vault root is the empty string.
func NormalizeFolder(folder string) string {
	trimmed := strings.Trim(strings.ReplaceAll(folder, "\\", "/"), "/")
	if trimmed == "." {
		return ""
	}
	return trimmed
}

func getSegments(folder string) []string {
	normalized := NormalizeFolder(folder)
	if normalized == "" {
		return nil
	}
	return strings.Split(normalized, "/")
}

func hasPrefix(segments, prefix []string) bool {
	if len(prefix) > len(segments) {
		return false
	}
	for i, one := range prefix {
		if !strings.EqualFold(segments[i], one) {
			return false
		}
	}
	return true
}

// CheckNesting returns nil when folder may be shared next to the shared folders given: not a shared folder or inside
// one, not holding one. The vault root, the empty folder, holds every folder, so it is shared only while no folder
// is. Folders are paths of the vault, compared by segment and without case.
func CheckNesting(folder string, shared []string) error {
	segments := getSegments(folder)
	for _, one := range shared {
		other := getSegments(one)
		if hasPrefix(segments, other) {
			return NestingError{Kind: ErrInsideShare, Folder: NormalizeFolder(folder), Shared: NormalizeFolder(one)}
		}
		if hasPrefix(other, segments) {
			return NestingError{Kind: ErrHoldsShare, Folder: NormalizeFolder(folder), Shared: NormalizeFolder(one)}
		}
	}
	return nil
}

func GetRelativePath(folder, filePath string) (string, bool) {
	prefix := getSegments(folder)
	segments := strings.Split(filePath, "/")
	if len(segments) <= len(prefix) || !hasPrefix(segments, prefix) {
		return "", false
	}
	return strings.Join(segments[len(prefix):], "/"), true
}

// GetShareName returns the name a reader gives the vault of the folder: its last segment.
func GetShareName(folder string) string {
	segments := getSegments(folder)
	if len(segments) == 0 {
		return ""
	}
	return segments[len(segments)-1]
}

// CleanName returns the name a received vault gets on this computer: a name from an owner that holds no separator and
// no character a platform refuses, does not end in a dot, is no Windows device name and is not empty.
func CleanName(name string) string {
	replaced := strings.Map(func(r rune) rune {
		if r == '/' || isForbiddenRune(r) {
			return '_'
		}
		return r
	}, name)
	cleaned := strings.TrimRight(strings.TrimSpace(replaced), ". ")
	if cleaned == "" {
		return "Shared"
	}
	if isDeviceName(cleaned) {
		return "_" + cleaned
	}
	return cleaned
}

func getBigEndian(value uint32) []byte { return binary.BigEndian.AppendUint32(nil, value) }

// GetSealContext returns the context the seal of an epoch key for a reader is made under.
func GetSealContext(shareID, reader []byte, epoch uint32) []byte {
	return bytes.Join([][]byte{[]byte(sealLabel), shareID, reader, getBigEndian(epoch)}, nil)
}

// GetOwnerBodyContext returns the context the owner body of an entry is sealed under.
func GetOwnerBodyContext(shareID []byte, version uint64) []byte {
	return binary.BigEndian.AppendUint64(bytes.Join([][]byte{[]byte(ownerBodyLabel), shareID}, nil), version)
}

// NewReaderCode returns the code a reader gives the owner: the chain of the reader.
func NewReaderCode(chain []byte) string {
	return readerPrefix + base64.RawURLEncoding.EncodeToString(chain)
}

// ParseReaderCode returns the chain a reader code holds, verified.
func ParseReaderCode(text string) (identity.Chain, error) {
	encoded, ok := strings.CutPrefix(strings.TrimSpace(text), readerPrefix)
	if !ok {
		return identity.Chain{}, ErrBadCode
	}
	raw, err := base64.RawURLEncoding.DecodeString(encoded)
	if err != nil {
		return identity.Chain{}, fmt.Errorf("%w: %w", ErrBadCode, err)
	}
	chain, err := identity.ParseChain(raw)
	if err != nil {
		return identity.Chain{}, fmt.Errorf("%w: %w", ErrBadCode, err)
	}
	return chain, nil
}

// NewInvitation returns the text of an invitation.
func NewInvitation(invitation Invitation) string {
	raw := bytes.Join([][]byte{invitation.ShareRootID, invitation.ReaderFingerprint[:], invitation.OwnerChain}, nil)
	return invitationPrefix + base64.RawURLEncoding.EncodeToString(raw)
}

func ParseInvitation(text string) (Invitation, error) {
	encoded, ok := strings.CutPrefix(strings.TrimSpace(text), invitationPrefix)
	// gomutants:disable-next-line BRANCH_IF reason="when ok is false encoded is empty, DecodeString returns empty slice, and the length check returns ErrBadCode"
	if !ok {
		return Invitation{}, ErrBadCode
	}
	raw, err := base64.RawURLEncoding.DecodeString(encoded)
	if err != nil {
		return Invitation{}, fmt.Errorf("%w: %w", ErrBadCode, err)
	}
	if len(raw) <= idSize+fingerprintSize {
		return Invitation{}, ErrBadCode
	}
	return Invitation{
		ShareRootID:       raw[:idSize],
		ReaderFingerprint: identity.Fingerprint(raw[idSize : idSize+fingerprintSize]),
		OwnerChain:        raw[idSize+fingerprintSize:],
	}, nil
}

func isForbiddenRune(r rune) bool {
	return unicode.IsControl(r) || strings.ContainsRune(`\:*?"<>|`, r)
}

func isDeviceName(name string) bool {
	stem, _, _ := strings.Cut(name, ".")
	switch upper := strings.ToUpper(strings.TrimRight(stem, " ")); upper {
	case "CON", "PRN", "AUX", "NUL", "CONIN$", "CONOUT$":
		return true
	default:
		return len(upper) == 4 && (strings.HasPrefix(upper, "COM") || strings.HasPrefix(upper, "LPT")) && upper[3] >= '1' && upper[3] <= '9'
	}
}
