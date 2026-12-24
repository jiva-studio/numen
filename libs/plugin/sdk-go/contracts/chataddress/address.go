// Package chataddress holds the addresses of conversations and messages in the current vault.
package chataddress

import (
	"errors"
	"regexp"
	"strings"
)

var (
	uuid         = regexp.MustCompile(`^[0-9A-Fa-f]{8}-[0-9A-Fa-f]{4}-[0-9A-Fa-f]{4}-[0-9A-Fa-f]{4}-[0-9A-Fa-f]{12}$`)
	errInvalidID = errors.New("invalid chat address identifier")
)

// Format returns the address of a message, or the address of the chat when messageID is empty.
func Format(chatID, messageID string) (string, error) {
	if !uuid.MatchString(chatID) {
		return "", errInvalidID
	}
	address := "numen://chat/" + strings.ToLower(chatID)
	if messageID == "" {
		return address, nil
	}
	if !uuid.MatchString(messageID) {
		return "", errInvalidID
	}
	return address + "/" + strings.ToLower(messageID), nil
}
