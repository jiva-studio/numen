package syncformat

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/jiva-studio/numen/libs/shared/identity"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/share"
)

const (
	linkPrefix  = "numen-share:"
	linkVersion = 1
	checkSize   = 4
	maxLinkSize = 2048
)

func getOwnerStateContext(shareID []byte) []byte {
	return bytes.Join([][]byte{[]byte(ownerStateLabel), shareID}, nil)
}

func mapSlice[From, To any](from []From, convert func(From) To) []To {
	if from == nil {
		return nil
	}
	to := make([]To, len(from))
	for i, one := range from {
		to[i] = convert(one)
	}
	return to
}

func toKeyRecord(entry share.KeyEntry) keyRecord {
	return keyRecord{Epoch: entry.Epoch, Key: entry.Key}
}

func fromKeyRecord(record keyRecord) share.KeyEntry {
	return share.KeyEntry{Epoch: record.Epoch, Key: record.Key}
}

func toReaderRecord(reader share.Reader) readerRecord {
	return readerRecord{
		Root: reader.Root, Box: reader.Box, Label: reader.Label, Fingerprint: reader.Fingerprint,
		AddedAt: reader.AddedAt, RemovedAt: reader.RemovedAt,
	}
}

func fromReaderRecord(record readerRecord) share.Reader {
	return share.Reader{
		Root: record.Root, Box: record.Box, Label: record.Label, Fingerprint: record.Fingerprint,
		AddedAt: record.AddedAt, RemovedAt: record.RemovedAt,
	}
}

// EncodeKeys returns the JSON of the keys.
func (Format) EncodeKeys(keys share.Keys) ([]byte, error) {
	raw, err := json.Marshal(mapSlice(keys, toKeyRecord))
	if err != nil {
		return nil, fmt.Errorf("encode the share keys: %w", err)
	}
	return raw, nil
}

// ParseKeys reads the JSON of keys.
func (Format) ParseKeys(raw []byte) (share.Keys, error) {
	var records []keyRecord
	if err := json.Unmarshal(raw, &records); err != nil {
		return nil, fmt.Errorf("read the share keys: %w", err)
	}
	return mapSlice(records, fromKeyRecord), nil
}

// EncodeOwnerBody returns the JSON of the body.
func (Format) EncodeOwnerBody(body share.OwnerBody) ([]byte, error) {
	record := ownerBodyRecord{Folder: body.Folder, Key: body.Key, Reader: nil, AccountEpoch: body.AccountEpoch, At: body.At}
	if body.Reader != nil {
		reader := toReaderRecord(*body.Reader)
		record.Reader = &reader
	}
	raw, err := json.Marshal(record)
	if err != nil {
		return nil, fmt.Errorf("encode the owner body: %w", err)
	}
	return raw, nil
}

// ParseOwnerBody reads the JSON of an owner body.
func (Format) ParseOwnerBody(raw []byte) (share.OwnerBody, error) {
	var record ownerBodyRecord
	if err := json.Unmarshal(raw, &record); err != nil {
		return share.OwnerBody{}, fmt.Errorf("read the owner body: %w", err)
	}
	body := share.OwnerBody{Folder: record.Folder, Key: record.Key, Reader: nil, AccountEpoch: record.AccountEpoch, At: record.At}
	if record.Reader != nil {
		reader := fromReaderRecord(*record.Reader)
		body.Reader = &reader
	}
	return body, nil
}

// SealOwnerPosition returns the JSON of the position sealed with the key under XChaCha20-Poly1305, bound to the share.
func (Format) SealOwnerPosition(random io.Reader, key [32]byte, shareID []byte, position share.OwnerPosition) ([]byte, error) {
	raw, err := json.Marshal(positionRecord{
		VaultID: position.VaultID, Version: position.Version, HeadID: position.HeadID, Epoch: position.Epoch, Folder: position.Folder,
		Keys: mapSlice(position.Keys, toKeyRecord), Readers: mapSlice(position.Readers, toReaderRecord), IsClosed: position.IsClosed,
		KeyAccountEpoch: position.KeyAccountEpoch,
	})
	if err != nil {
		return nil, fmt.Errorf("encode the owner position: %w", err)
	}
	return seal(random, key, getOwnerStateContext(shareID), raw)
}

// OpenOwnerPosition answers share.ErrCannotOpen for a position sealed with another key or bound to another share.
func (Format) OpenOwnerPosition(key [32]byte, shareID, sealed []byte) (share.OwnerPosition, error) {
	raw, err := open(key, getOwnerStateContext(shareID), sealed)
	if err != nil {
		return share.OwnerPosition{}, share.ErrCannotOpen
	}
	var record positionRecord
	if err := json.Unmarshal(raw, &record); err != nil {
		return share.OwnerPosition{}, fmt.Errorf("read the owner position: %w", err)
	}
	return share.OwnerPosition{
		VaultID: record.VaultID, Version: record.Version, HeadID: record.HeadID, Epoch: record.Epoch, Folder: record.Folder,
		Keys: mapSlice(record.Keys, fromKeyRecord), Readers: mapSlice(record.Readers, fromReaderRecord), IsClosed: record.IsClosed,
		KeyAccountEpoch: record.KeyAccountEpoch,
	}, nil
}

// EncodeLinkMessage returns the bytes sent over the channel.
func (Format) EncodeLinkMessage(message share.LinkMessage) []byte {
	raw, err := json.Marshal(messageRecord{Kind: message.Kind, Chain: message.Chain, Name: message.Name, Invitation: message.Invitation})
	if err != nil {
		return nil
	}
	return raw
}

// DecodeLinkMessage reads the bytes of a message; bytes of another format are share.ErrBadMessage.
func (Format) DecodeLinkMessage(raw []byte) (share.LinkMessage, error) {
	var record messageRecord
	if err := json.Unmarshal(raw, &record); err != nil {
		return share.LinkMessage{}, fmt.Errorf("%w: %w", share.ErrBadMessage, err)
	}
	return share.LinkMessage{Kind: record.Kind, Chain: record.Chain, Name: record.Name, Invitation: record.Invitation}, nil
}

// NewLink returns the text of the link: a prefix, then the base64url of the body and four bytes of its digest, which
// catch a link that was cut or mistyped.
func (Format) NewLink(invitation share.LinkInvitation) (string, error) {
	raw, err := json.Marshal(linkRecord{
		Version: linkVersion, Payload: invitation.Payload.Text(), Folder: share.CleanName(invitation.Folder),
		Fingerprint: invitation.Fingerprint, ExpiresAt: invitation.ExpiresAt.Unix(),
	})
	if err != nil {
		return "", fmt.Errorf("write the link: %w", err)
	}
	digest := sha256.Sum256(raw)
	return linkPrefix + base64.RawURLEncoding.EncodeToString(append(raw, digest[:checkSize]...)), nil
}

// ParseLink returns the invitation a link holds. A text that is not a link of this version, whose digest does not match
// or whose key, channel or server is malformed is share.ErrBadLink.
func (Format) ParseLink(text string) (share.LinkInvitation, error) {
	encoded, ok := strings.CutPrefix(strings.TrimSpace(text), linkPrefix)
	if !ok || len(encoded) > maxLinkSize {
		return share.LinkInvitation{}, share.ErrBadLink
	}
	raw, err := base64.RawURLEncoding.DecodeString(encoded)
	if err != nil || len(raw) <= checkSize {
		return share.LinkInvitation{}, share.ErrBadLink
	}
	body, check := raw[:len(raw)-checkSize], raw[len(raw)-checkSize:]
	digest := sha256.Sum256(body)
	if string(digest[:checkSize]) != string(check) {
		return share.LinkInvitation{}, share.ErrBadLink
	}
	var parsed linkRecord
	if err := json.Unmarshal(body, &parsed); err != nil || parsed.Version != linkVersion {
		return share.LinkInvitation{}, share.ErrBadLink
	}
	payload, err := identity.ParseLinkPayload(parsed.Payload)
	if err != nil || payload.Server == "" {
		return share.LinkInvitation{}, share.ErrBadLink
	}
	return share.LinkInvitation{
		Payload: payload, Folder: share.CleanName(parsed.Folder), Fingerprint: parsed.Fingerprint, ExpiresAt: time.Unix(parsed.ExpiresAt, 0).UTC(),
	}, nil
}
