// Package keyfile holds the words of the file a computer without a system keychain keeps its keys in.
package keyfile

import "errors"

// ErrWrongPassphrase is the passphrase that does not open the key file.
var ErrWrongPassphrase = errors.New("the passphrase does not open the key file")

// ErrEmptyPassphrase is a passphrase of no characters.
var ErrEmptyPassphrase = errors.New("the passphrase is empty")

// MinPassphraseLength is the fewest characters a new passphrase of the key file has.
const MinPassphraseLength = 10

// ErrShortPassphrase is a new passphrase of fewer than MinPassphraseLength characters.
var ErrShortPassphrase = errors.New("the passphrase is too short")

// Mode is how the key file keeps the keys.
type Mode string

const (
	// Unset is a file the person has not chosen a mode for.
	Unset Mode = ""
	// Plaintext keeps the keys as readable text.
	Plaintext Mode = "plaintext"
	// Passphrase keeps the keys encrypted with a passphrase.
	Passphrase Mode = "passphrase"
)

// WarningUnset is the warning the window shows while the file is in use and no mode is chosen.
const WarningUnset = "This machine has no system keychain. Numen will not store keys until you choose a passphrase or a plaintext file."

// WarningPlaintext is the warning the window shows while the file holds its keys as plaintext.
const WarningPlaintext = "This machine has no system keychain. Keys are stored as plaintext in the credentials file; anyone who can read your files can read them."

// GetWarning returns the warning the window shows for a file in use that keeps its keys unprotected or has no mode
// yet, and nothing for any other state.
func GetWarning(isInUse bool, mode Mode) string {
	if !isInUse {
		return ""
	}
	switch mode {
	case Unset:
		return WarningUnset
	case Plaintext:
		return WarningPlaintext
	case Passphrase:
		return ""
	}
	return ""
}

// State is how the key file is kept now.
type State struct {
	IsInUse  bool
	Mode     Mode
	Warning  string
	IsLocked bool
}
