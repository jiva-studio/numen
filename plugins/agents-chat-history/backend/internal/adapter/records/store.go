// Package records stores the archive in a single vault's plugin folder.
package records

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"sync/atomic"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/domain/conversation"
	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/ports"
)

// Folder is one plugin store bound to a vault.
type Folder interface {
	host.StoreReader
	Write(context.Context, string, []byte) error
	Delete(context.Context, string) error
}

// Store holds the archive files for one vault. The files of the turns and the names are the record of the chats, and
// the catalog is a list of them that each device keeps for itself.
type Store struct {
	folder     Folder
	reported   *sync.Map
	needsMerge *atomic.Bool
}

// New returns the records of the vault the folder belongs to.
func New(folder Folder) ports.Records {
	store := Store{folder: folder, reported: new(sync.Map), needsMerge: new(atomic.Bool)}
	store.RequestMerge()
	return ports.Records{RecordReader: store, RecordWriter: store, Policies: store, StoreCleanup: store}
}

// RequestMerge makes the next ReadCatalog compare the catalog with the files.
func (s Store) RequestMerge() { s.needsMerge.Store(true) }

// ReportSkipped logs each unreadable chat once.
func (s Store) ReportSkipped(chatID string, err error) {
	if _, isReported := s.reported.LoadOrStore(chatID, true); !isReported {
		slog.Warn("chat record cannot be read", "chat", chatID, "error", err)
	}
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

func createCatalog() conversation.Catalog {
	return conversation.Catalog{Revision: 0, Chats: map[string]conversation.Chat{}, Deleted: map[string]bool{}, Waits: nil}
}

func isMissing(err error) bool {
	return errors.Is(err, host.ErrNotExist) || errors.Is(err, conversation.ErrCorrupt)
}

// ReadCatalog finishes an interrupted deletion and returns the list. A missing or damaged catalog is built again from
// the files.
func (s Store) ReadCatalog(ctx context.Context) (conversation.Catalog, error) {
	found, err := readStoredCatalog(ctx, s.folder)
	if isMissing(err) {
		s.RequestMerge()
		found, err = encodeCatalog(createCatalog()), nil
	}
	if err != nil {
		return conversation.Catalog{}, err
	}
	if found.IsClearing {
		return conversation.Catalog{}, conversation.ErrConflict
	}
	if found.Deleting != "" {
		if err := s.finishDeletion(ctx, found); err != nil {
			return conversation.Catalog{}, err
		}
	}
	if !s.needsMerge.Swap(false) {
		return found.decode(), nil
	}
	merged, err := s.mergeFiles(ctx, found.decode())
	if err != nil {
		s.RequestMerge()
		return conversation.Catalog{}, err
	}
	return merged, nil
}

func readStoredCatalog(ctx context.Context, folder Folder) (storedCatalog, error) {
	encoded, err := readValue[catalogFileData](ctx, folder, catalogFile)
	if err != nil {
		return storedCatalog{}, err
	}
	var found storedCatalog
	if sha256.Sum256(encoded.Contents) != encoded.Checksum || json.Unmarshal(encoded.Contents, &found) != nil || found.Chats == nil || found.Deleted == nil {
		return storedCatalog{}, conversation.ErrCorrupt
	}
	return found, nil
}

func writeCatalog(ctx context.Context, folder Folder, catalog storedCatalog) error {
	raw, err := json.Marshal(catalog)
	if err != nil {
		return err
	}
	return writeValue(ctx, folder, catalogFile, catalogFileData{Contents: raw, Checksum: sha256.Sum256(raw)})
}

// ReadTurn loads the question and its answer from one file. A finished turn is read before a pending one.
func (s Store) ReadTurn(ctx context.Context, chatID, runID string) (conversation.Turn, error) {
	stored, err := readValue[storedTurn](ctx, s.folder, getFinishedName(chatID, runID))
	if errors.Is(err, host.ErrNotExist) {
		stored, err = readValue[storedTurn](ctx, s.folder, getPendingName(chatID, runID))
	}
	if err != nil {
		return conversation.Turn{}, err
	}
	turn := stored.decode()
	if turn.ChatID != chatID || turn.Reference.RunID != runID ||
		!conversation.IsID(turn.Reference.QuestionID) || !conversation.IsID(turn.Reference.AnswerID) {
		return conversation.Turn{}, conversation.ErrCorrupt
	}
	return turn, nil
}

// SaveTurn writes the turn, then the catalog. A write that fails between them is completed by the next merge.
func (s Store) SaveTurn(ctx context.Context, catalog conversation.Catalog, turn conversation.Turn) error {
	chatID, runID := turn.ChatID, turn.Reference.RunID
	name := getFinishedName(chatID, runID)
	if turn.Status == conversation.Pending {
		name = getPendingName(chatID, runID)
	}
	if err := s.save(ctx, catalog, name, encodeTurn(turn), catalog.Chats[chatID].AddTurn(turn)); err != nil {
		return err
	}
	if turn.Status == conversation.Pending {
		return nil
	}
	if err := deleteFile(ctx, s.folder, getPendingName(chatID, runID)); err != nil {
		s.RequestMerge()
		return err
	}
	return nil
}

func (s Store) SaveName(ctx context.Context, catalog conversation.Catalog, chatID string, name conversation.Name) error {
	return s.save(ctx, catalog, getFinishedName(chatID, nameKey), storedName(name), catalog.Chats[chatID].SetName(name))
}

// SaveCatalog writes the list alone, for a change that no file of a chat has.
func (s Store) SaveCatalog(ctx context.Context, catalog conversation.Catalog) error {
	return writeCatalog(ctx, s.folder, encodeCatalog(catalog))
}

func (s Store) save(ctx context.Context, catalog conversation.Catalog, name string, value any, chat conversation.Chat) error {
	if err := writeValue(ctx, s.folder, name, value); err != nil {
		s.RequestMerge()
		return err
	}
	catalog.PutChat(chat)
	if err := writeCatalog(ctx, s.folder, encodeCatalog(catalog)); err != nil {
		s.RequestMerge()
		return err
	}
	return nil
}
