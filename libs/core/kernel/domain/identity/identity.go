// Package identity is the account identity of this device as the person sees it: two fingerprints
// and the name of the device. The keys behind it stay in the core.
package identity

import (
	"errors"
	"fmt"
	"time"
)

var (
	// ErrNoIdentity means this device holds no identity.
	ErrNoIdentity = errors.New("this device has no identity")
	// ErrIdentityExists means this device already holds an identity, which creating never overwrites.
	ErrIdentityExists = errors.New("this device already has an identity")
	// ErrInvalidWords means the recovery words are not a valid set of 12 words.
	ErrInvalidWords = errors.New("the recovery words are not valid")
	// ErrKeyStore means the key store of the machine refused to read or keep the identity.
	ErrKeyStore = errors.New("the key store failed")
	// ErrCannotOpen means sealed data does not open for this plugin, context and account.
	ErrCannotOpen = errors.New("the sealed data cannot be opened")
	// ErrNoPendingRestore means no restored identity waits to be joined to a chain of its root.
	ErrNoPendingRestore = errors.New("no restore is pending")
	// ErrInvalidChain means a chain does not verify or does not belong to the recovery words.
	ErrInvalidChain = errors.New("the device chain is not valid for these recovery words")
	// ErrInvalidSheets means the sheets entered are not sheets of one valid kit.
	ErrInvalidSheets = errors.New("the sheets are not valid")
	// ErrNotEnoughSheets means fewer than two sheets were entered.
	ErrNotEnoughSheets = errors.New("two sheets are needed")
	// ErrOtherAccount means the proof belongs to another account than the one of this device.
	ErrOtherAccount = errors.New("the proof belongs to another account")
	// ErrInvalidChainMark means the chain mark of a recovery kit is not a number, a dash and 32 hex digits.
	ErrInvalidChainMark = errors.New("the chain mark of the recovery kit is not valid")
	// ErrChainOutdated means the chain the server holds is older than the chain mark of the recovery kit, or is another history, or the
	// server holds none: the join of the restored identity was refused, and the identity and its pending join stay as they were.
	ErrChainOutdated = errors.New("the server holds an older chain than the recovery kit names")
	// ErrNoKeptWords means this device keeps no recovery words: the backup of the identity is made, or the device
	// joined the identity by a restore or a link.
	ErrNoKeptWords = errors.New("this device keeps no recovery words")
	// ErrWrongWord means a word of the check of the recovery words is not the word at its position.
	ErrWrongWord = errors.New("a word of the check is not the word at its position")
	// ErrRestorePending means the join of a restored identity is pending, so the identity signs and seals nothing for a plugin.
	ErrRestorePending = errors.New("a restore of the identity is in progress")
	// ErrUserCheckFailed means the person did not pass the check of the system (the password, Touch ID or Windows
	// Hello) or closed it.
	ErrUserCheckFailed = errors.New("the check of the system did not pass")
)

// Identity is what a person can see of the identity of this device. IsBackedUp is false while this device keeps the
// recovery words of an identity whose backup is not made.
type Identity struct {
	AccountFingerprint string
	DeviceFingerprint  string
	DeviceName         string
	DeviceAddedAt      time.Time
	IsRevoked          bool
	KeyEpoch           uint32
	IsBackedUp         bool
}

// WordAnswer is one answer of the check of the recovery words: the word the person wrote at a 1-based position.
type WordAnswer struct {
	Position int
	Word     string
}

// CheckedWordCount is the number of words the check of the recovery words asks for.
const CheckedWordCount = 3

// Public is what the identity of this device shows to a plugin and to a server: fingerprints, the
// public signing key of the device, the signed device chain and whether its backup is made. It holds no secret.
type Public struct {
	AccountFingerprint string
	DeviceFingerprint  string
	DeviceSignKey      []byte
	Chain              []byte
	KeyEpoch           uint32
	ChainLength        int
	IsRevoked          bool
	IsBackedUp         bool
}

// PendingRestore is what the pending join of a restored identity shows to a plugin: public keys only.
type PendingRestore struct {
	IsPending     bool
	RootSignKey   []byte
	DeviceSignKey []byte
}

// Kit is three sheets of one recovery kit for the account of this device, made at CreatedAt.
type Kit struct {
	ID                 string
	AccountFingerprint string
	ChainMark          string
	CreatedAt          time.Time
	Sheets             []Sheet
}

// Sheet is one sheet of a kit: its number and its 33 words.
type Sheet struct {
	Number int
	Words  []string
}

var (
	ErrLinkText = errors.New("the text is not a link")
	// ErrOwnDevice means the device to revoke is this device.
	ErrOwnDevice = errors.New("a device cannot revoke itself")
	// ErrUnknownDevice means the device is not an active device of the account.
	ErrUnknownDevice = errors.New("the device is not active in the account")
)

// SheetError names the sheet that makes a set of sheets invalid by its 1-based position in the sheets given, and
// whether it repeats an earlier sheet. It carries no word.
type SheetError struct {
	Position    int
	IsDuplicate bool
	Err         error
}

func (e *SheetError) Error() string { return fmt.Sprintf("sheet %d: %v", e.Position, e.Err) }

func (e *SheetError) Unwrap() error { return e.Err }
