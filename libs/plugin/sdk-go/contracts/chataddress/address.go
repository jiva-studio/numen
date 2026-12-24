// Package chataddress holds the addresses of conversations and messages in the current vault.
package chataddress

import (
	"errors"
	"regexp"
	"strings"
)

var (
	uuid         = regexp.MustCompile(`^[0-9A-Fa-f]{8}-[0-9A-Fa-f]{4}-[0-9A-Fa-f]{4}-[0-9A-Fa-f]{4}-[0-9A-Fa-f]{12}$`)
	namespace    = regexp.MustCompile(`(?i)^numen://chat($|[/?#\\%])`)
	errInvalidID = errors.New("invalid chat address identifier")
)

const prefix = "numen://chat/"

type Kind string

const (
	Chat    Kind = "chat"
	Invalid Kind = "invalid"
	Other   Kind = "other"
)

type Address struct {
	Kind      Kind
	ChatID    string
	MessageID string
}

// Parse classifies a link before file resolution. Only Other can name a file.
func Parse(href string) Address {
	address := strings.TrimSpace(href)
	if !namespace.MatchString(address) {
		return Address{Kind: Other, ChatID: "", MessageID: ""}
	}
	invalid := Address{Kind: Invalid, ChatID: "", MessageID: ""}
	ids, ok := strings.CutPrefix(address, prefix)
	if !ok {
		return invalid
	}
	chatID, messageID, hasMessage := strings.Cut(ids, "/")
	if !uuid.MatchString(chatID) || hasMessage && !uuid.MatchString(messageID) {
		return invalid
	}
	return Address{Kind: Chat, ChatID: strings.ToLower(chatID), MessageID: strings.ToLower(messageID)}
}

// Format returns the address of a message, or the address of the chat when messageID is empty.
func Format(chatID, messageID string) (string, error) {
	if !uuid.MatchString(chatID) {
		return "", errInvalidID
	}
	address := prefix + strings.ToLower(chatID)
	if messageID == "" {
		return address, nil
	}
	if !uuid.MatchString(messageID) {
		return "", errInvalidID
	}
	return address + "/" + strings.ToLower(messageID), nil
}
