// Package records stores the archive in a single vault's plugin folder.
package records

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"strings"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/domain/conversation"
)

const catalogFile = "catalog.json"

// Folder is one plugin store bound to a vault.
type Folder interface {
	host.StoreReader
	Write(context.Context, string, []byte) error
	Delete(context.Context, string) error
}

// Store holds the archive files for one vault.
type Store struct {
	folder          Folder
	invalidateEntry func(context.Context, string) error
}

func New(folder Folder) Store {
	return Store{folder: folder, invalidateEntry: nil}
}

// NewWithInvalidation returns a store that calls invalidateEntry with each deleted chat until the call succeeds.
func NewWithInvalidation(folder Folder, invalidateEntry func(context.Context, string) error) Store {
	store := New(folder)
	store.invalidateEntry = invalidateEntry
	return store
}

func getTurnName(chatID string, position int) string {
	return fmt.Sprintf("turn-%s-%016d.json", chatID, position)
}

func readValue[T any](ctx context.Context, folder Folder, name string) (T, error) {
	var value T
	raw, err := folder.Read(ctx, name)
	if err != nil {
		return value, err
	}
	if err := json.Unmarshal(raw, &value); err != nil {
		return value, fmt.Errorf("%w: %s: %w", conversation.ErrCorrupt, name, err)
	}
	return value, nil
}

func writeValue(ctx context.Context, folder Folder, name string, value any) error {
	raw, err := json.Marshal(value)
	if err != nil {
		return err
	}
	return folder.Write(ctx, name, raw)
}

type catalogFileData struct {
	Contents json.RawMessage `json:"contents"`
	Checksum [32]byte        `json:"checksum"`
}

// ReadCatalog resolves an unfinished operation before returning the list.
func (s Store) ReadCatalog(ctx context.Context) (conversation.Catalog, error) {
	found, err := s.readStoredCatalog(ctx)
	if errors.Is(err, host.ErrNotExist) {
		return s.readEmptyCatalog(ctx)
	}
	if err != nil {
		return conversation.Catalog{}, err
	}
	if found.IsClearing {
		return conversation.Catalog{}, conversation.ErrConflict
	}
	if found.Operation != nil {
		return s.recoverOperation(ctx, found)
	}
	s.retryInvalidations(ctx, found)
	return found.decode(), nil
}

func (s Store) readStoredCatalog(ctx context.Context) (storedCatalog, error) {
	encoded, err := readValue[catalogFileData](ctx, s.folder, catalogFile)
	if err != nil {
		return storedCatalog{}, err
	}
	var found storedCatalog
	if sha256.Sum256(encoded.Contents) != encoded.Checksum || json.Unmarshal(encoded.Contents, &found) != nil || found.Chats == nil || found.Deleted == nil {
		return storedCatalog{}, conversation.ErrCorrupt
	}
	return found, nil
}

func (s Store) writeCatalog(ctx context.Context, catalog storedCatalog) error {
	raw, err := json.Marshal(catalog)
	if err != nil {
		return err
	}
	return writeValue(ctx, s.folder, catalogFile, catalogFileData{Contents: raw, Checksum: sha256.Sum256(raw)})
}

// ReadTurn loads the question and its reserved answer from one file.
func (s Store) ReadTurn(ctx context.Context, id string, position int) (conversation.Turn, error) {
	stored, err := readValue[storedTurn](ctx, s.folder, getTurnName(id, position))
	if err != nil {
		return conversation.Turn{}, err
	}
	turn, err := stored.decode()
	if err != nil {
		return conversation.Turn{}, err
	}
	if turn.Summary.ChatID != id || !conversation.IsID(turn.Reference.RunID) ||
		!conversation.IsID(turn.Reference.QuestionID) || !conversation.IsID(turn.Reference.AnswerID) {
		return conversation.Turn{}, conversation.ErrCorrupt
	}
	return turn, nil
}

// SaveTurn records the intended replacement before writing the pair.
func (s Store) SaveTurn(ctx context.Context, catalog conversation.Catalog, position int, turn conversation.Turn) error {
	stored, err := encodeTurn(turn)
	if err != nil {
		return err
	}
	id := turn.Summary.ChatID
	ref := storedReference(turn.Reference)
	pending := encodeCatalog(catalog)
	pending.Operation = &operation{ChatID: id, Position: position, Reference: &ref}
	if err := s.writeCatalog(ctx, pending); err != nil {
		return err
	}
	if err := writeValue(ctx, s.folder, getTurnName(id, position), stored); err != nil {
		return err
	}
	if err := s.checkIntent(ctx, pending); err != nil {
		return err
	}
	return s.writeCatalog(ctx, pending.applyTurn(turn))
}

func (s Store) checkIntent(ctx context.Context, pending storedCatalog) error {
	encoded, err := readValue[catalogFileData](ctx, s.folder, catalogFile)
	if err != nil {
		return err
	}
	raw, err := json.Marshal(pending)
	if err != nil {
		return err
	}
	if sha256.Sum256(raw) != encoded.Checksum || sha256.Sum256(encoded.Contents) != encoded.Checksum {
		return conversation.ErrConflict
	}
	return nil
}

func (catalog storedCatalog) applyTurn(turn conversation.Turn) storedCatalog {
	op := catalog.Operation
	chat := catalog.Chats[op.ChatID]
	if op.Position == len(chat.Turns) {
		chat.Turns = append(chat.Turns, *op.Reference)
	}
	chat.Summary = storedSummary(turn.Summary)
	catalog.Chats[op.ChatID] = chat
	catalog.Revision = turn.Summary.Revision
	catalog.Operation = nil
	return catalog
}

// DeleteChat hides the chat before removing its files.
func (s Store) DeleteChat(ctx context.Context, catalog conversation.Catalog, id string) error {
	pending := encodeCatalog(catalog)
	pending.Operation = &operation{ChatID: id, Position: 0, Reference: nil}
	if err := s.writeCatalog(ctx, pending); err != nil {
		return err
	}
	return s.finishDeletion(ctx, pending)
}

func (s Store) finishDeletion(ctx context.Context, pending storedCatalog) error {
	files, err := s.folder.List(ctx)
	if err != nil {
		return err
	}
	for _, file := range files {
		id, ok := parseTurnName(file.Name)
		if ok && id == pending.Operation.ChatID {
			if err := s.folder.Delete(ctx, file.Name); err != nil && !errors.Is(err, host.ErrNotExist) {
				return err
			}
		}
	}
	id := pending.Operation.ChatID
	pending.Operation = nil
	pending.Deleted[id] = s.invalidateEntry == nil || s.invalidateEntry(ctx, id) == nil
	return s.writeCatalog(ctx, pending)
}

func (s Store) retryInvalidations(ctx context.Context, catalog storedCatalog) {
	if s.invalidateEntry == nil {
		return
	}
	changed := false
	for id, acknowledged := range catalog.Deleted {
		if acknowledged {
			continue
		}
		if err := s.invalidateEntry(ctx, id); err != nil {
			break
		}
		catalog.Deleted[id] = true
		changed = true
	}
	if !changed {
		return
	}
	if err := s.writeCatalog(ctx, catalog); err != nil {
		slog.Warn("chat cleanup acknowledgment could not be saved", "error", err)
	}
}

func parseTurnName(name string) (string, bool) {
	value, ok := strings.CutPrefix(name, "turn-")
	if !ok || len(value) != 36+1+16+5 {
		return "", false
	}
	id := value[:36]
	position, err := strconv.Atoi(value[37:53])
	if err != nil || position < 0 || !conversation.IsID(id) || name != getTurnName(id, position) {
		return "", false
	}
	return id, true
}
