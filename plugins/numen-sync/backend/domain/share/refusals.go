package share

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/healthkey"
)

var (
	// ErrNotConnected means the vault is not synced.
	ErrNotConnected = errors.New("this vault is not synced: sync it first to share it")
	// ErrReceivedVault means the vault is a shared vault, which is not shared again or synced as an own vault.
	ErrReceivedVault = errors.New("a shared vault cannot be shared again")
	// ErrReceivedNotSynced means a shared vault is connected as a synced vault.
	ErrReceivedNotSynced = errors.New("a shared vault cannot be synced again")
	// ErrOwnIdentity means the reader code is the code of the owner.
	ErrOwnIdentity = errors.New("that is your own identity")
	// ErrAlreadyReader means the person is a reader of the folder already.
	ErrAlreadyReader = errors.New("this person already reads the folder")
	// ErrChangedIdentity means a label is used by a reader with another root and the caller has not confirmed.
	ErrChangedIdentity = errors.New("this person has another identity than before")
	// ErrReaderNotAdded means the server refused to add the reader and gave no reason: the root may have no account.
	ErrReaderNotAdded = errors.New("the reader could not be added; the reader may not have signed in to sync yet")
	// ErrNotForThisAccount means an invitation names the fingerprint of another reader.
	ErrNotForThisAccount = errors.New("this invitation is for another person")
	// ErrAlreadyReceived means this device holds the share already.
	ErrAlreadyReceived = errors.New("this share is received already")
	// ErrOwnerChanged means an invitation for a known share carries another owner root than the pinned one.
	ErrOwnerChanged = errors.New("the owner identity changed")
	// ErrEnded means the owner removed the reader or stopped the share.
	ErrEnded = errors.New("the owner ended this share")
	// ErrDamagedLog means the share log fails the checks of a reader.
	ErrDamagedLog = errors.New("the share log is damaged")
	// ErrRolledBack means the server served an older state of the share than this reader has seen: a log that lacks its
	// last entry, a log with another entry in its place, a file back at an older revision, or a revision of an epoch the
	// log has not reached.
	ErrRolledBack = errors.New("the share went back to an older state")
	// ErrNotReady means the owner has not finished making the share, so no reader is added yet.
	ErrNotReady = errors.New("the share is not ready for readers")
)

var (
	// ErrUnknownReader means the folder has no reader with the fingerprint.
	ErrUnknownReader = errors.New("this person does not read the folder")
	// ErrNoShare means the server returned no share for this account.
	ErrNoShare = errors.New("the sync server has no such share")
	// ErrUnknownShare means the server has no such share for this account.
	ErrUnknownShare = errors.New("this share does not exist or is not meant for you")
	// ErrLogBusy means other devices of the owner changed the share log first, every time.
	ErrLogBusy = errors.New("the share log changed on another device again and again")
	// ErrRotationPending means a shared folder needs a new key, because a reader revoked a device, and the key could not be changed yet.
	ErrRotationPending = errors.New("a shared folder waits for a new key after a reader removed a device")
	// ErrNotShared means the folder has no share to change.
	ErrNotShared = errors.New("the folder is not shared")
	// ErrShareFull means the folder has the most active readers a share takes.
	ErrShareFull = errors.New("the folder has the most readers (10,000)")
	// ErrShareLogFull means the sync server keeps no more changes of the sharing of the folder.
	ErrShareLogFull = errors.New("this folder has had too many sharing changes; stop sharing it and share it again")
	// ErrLabelTooLong means the name the owner gives a reader is over 200 bytes.
	ErrLabelTooLong = errors.New("the name is too long")
)

var (
	// ErrBadLink means a text is not a link a folder is shared by, or it was cut or changed.
	ErrBadLink = errors.New("this is not a share link, or it is damaged")
	// ErrLinkExpired means the link stopped working: it is older than its lifetime or the sharer closed it.
	ErrLinkExpired = errors.New("this share link has expired")
	// ErrLinkOtherServer means the link is for another sync server than the one this computer is set to.
	ErrLinkOtherServer = errors.New("this share link is for another sync server")
	// ErrLinkUsed means another person used the link before.
	ErrLinkUsed = errors.New("this share link was used by another person")
	// ErrFingerprintNotConfirmed means the fingerprint the sharer confirmed is not the fingerprint of the person who asks to read.
	ErrFingerprintNotConfirmed = errors.New("the fingerprint is not the one of the person who asks; check it with the person again")
	// ErrUnknownRequest means no request to read a folder has that id, or it was answered or expired.
	ErrUnknownRequest = errors.New("this request does not exist any more")
	// ErrLinkDeclined means the sharer declined the request.
	ErrLinkDeclined = errors.New("the owner declined the request")
	// ErrApprovalSending means the sharer allowed the request and its invitation is still being sent, so it cannot be declined.
	ErrApprovalSending = errors.New("this person is allowed already; the invitation is being sent")
	// ErrLinkMismatch means what the sharer sent is not what the link promised: another fingerprint than the link names.
	ErrLinkMismatch = errors.New("the answer does not match the link")
)

var (
	// ErrReceivedStop means a shared vault is left, not stopped.
	ErrReceivedStop = errors.New("this folder is shared with you; leave it instead")
	// ErrNotReceived means the vault is not a folder another person shares with this account.
	ErrNotReceived = errors.New("this folder is not shared with you")
	// ErrNotLeft means a shared folder is still shared with this account on this device, because a change of the list of
	// the vaults or of the files of the sync failed.
	ErrNotLeft = errors.New("the folder was not left: the change could not be saved on this device")
)

// EndedError names the log entry at which a share ended.
type EndedError struct {
	Version uint64
	Cause   error
}

func (e EndedError) Error() string {
	if e.Cause != nil {
		return e.Cause.Error()
	}
	return fmt.Sprintf("the share ended at version %d", e.Version)
}
func (e EndedError) Unwrap() error { return e.Cause }

// ErrRateLimited means the server refused a share download for now; RateLimitedError is it.
var ErrRateLimited = errors.New("the share is rate limited")

// RateLimitedError reports the wait before another share download; it is ErrRateLimited.
type RateLimitedError struct {
	RetryAfter time.Duration
	Cause      error
}

func (e RateLimitedError) Error() string {
	if e.Cause != nil {
		return e.Cause.Error()
	}
	return fmt.Sprintf("the share is rate limited for %s", e.RetryAfter)
}
func (e RateLimitedError) Is(target error) bool { return target == ErrRateLimited }
func (e RateLimitedError) Unwrap() error        { return e.Cause }

// RotationPendingError names the shared folders that still wait for a new key; it is ErrRotationPending.
type RotationPendingError struct {
	Folders []string
}

func (e RotationPendingError) Error() string {
	return fmt.Sprintf("%s: %s", ErrRotationPending, strings.Join(e.Folders, ", "))
}
func (e RotationPendingError) Unwrap() error { return ErrRotationPending }

// RotationPendingKey is the prefix of the key of the warning of the shared folders of a vault that wait for a new key.
const RotationPendingKey = "share-rotation-pending"

// GetRotationPendingText is what the warning of shared folders that wait for a new key says, in at most limit characters. Where
// the names of all folders do not fit, it names the first, shortened, and the count of the others.
func GetRotationPendingText(folders []string, limit int) string {
	quoted := make([]string, len(folders))
	for i, folder := range folders {
		quoted[i] = strconv.Quote(folder)
	}
	if len(folders) > 1 {
		text := fmt.Sprintf("The shared folders %s need a new key before notes are sent; the next sync tries again", strings.Join(quoted, ", "))
		if utf8.RuneCountInString(text) <= limit {
			return text
		}
	}
	first := folders[0]
	text := formatFirstPending(first, len(folders)-1)
	if over := utf8.RuneCountInString(text) - limit; over > 0 {
		return formatFirstPending(healthkey.ShortenName(first, utf8.RuneCountInString(first)-over), len(folders)-1)
	}
	return text
}

func formatFirstPending(first string, others int) string {
	subject := fmt.Sprintf("The shared folder %q needs", first)
	if others > 0 {
		subject = fmt.Sprintf("The shared folder %q and %d more need", first, others)
	}
	return subject + " a new key before notes are sent; the next sync tries again"
}
