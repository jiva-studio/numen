// Package keyentry names the entries the core keeps in the key store and the fingerprint a secret carries.
package keyentry

import (
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"strings"
)

// PendingRestore is the entry that holds the restore of an identity that waits for the account chain of a sync plugin.
const PendingRestore = "pending-restore"

const (
	licensePrefix        = "license/"
	connectionPrefix     = "connection/"
	fingerprintSeparator = ":"
)

// GetLicenseName returns the entry that holds the envelope of a license.
func GetLicenseName(licenseID string) string { return licensePrefix + licenseID }

// GetConnectionName returns the entry that holds the value of a secret field of a connection.
func GetConnectionName(id, key string) string { return connectionPrefix + id + "/" + key }

// GetFingerprint returns the hash of the type and address of a connection. A secret stored with it is
// read back only while the connection still has both.
func GetFingerprint(typeID, address string) string {
	sum := sha256.Sum256([]byte(typeID + "\x00" + address))
	return hex.EncodeToString(sum[:])
}

// EncodeSecret returns the entry text of a secret value stored under a fingerprint.
func EncodeSecret(fingerprint, value string) string {
	return fingerprint + fingerprintSeparator + value
}

// HasFingerprint reports whether the entry was stored under the fingerprint.
func HasFingerprint(entry, fingerprint string) bool {
	stored, _, found := strings.Cut(entry, fingerprintSeparator)
	return found && subtle.ConstantTimeCompare([]byte(stored), []byte(fingerprint)) == 1
}

// ReadSecret returns the value of an entry stored under the fingerprint, and false for any other entry.
func ReadSecret(entry, fingerprint string) (string, bool) {
	if !HasFingerprint(entry, fingerprint) {
		return "", false
	}
	_, value, _ := strings.Cut(entry, fingerprintSeparator)
	return value, true
}
