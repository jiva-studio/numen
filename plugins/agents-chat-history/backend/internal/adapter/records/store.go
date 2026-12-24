// Package records stores the archive in a single vault's plugin folder.
package records

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/domain/conversation"
)

const (
	privateFile   = "numen.private"
	catalogueFile = "catalogue.json"
	pendingFile   = "pending"
)

// Folder is one plugin store bound to a vault.
type Folder interface {
	host.StoreReader
	Write(context.Context, string, []byte) error
	Delete(context.Context, string) error
}

// Store holds the archive files for one vault.
type Store struct {
	folder Folder
}

func New(folder Folder) Store {
	return Store{folder: folder}
}

func getTurnName(chatID string, position int) string {
	return fmt.Sprintf("turn-%s-%016d.json", chatID, position)
}

func getDeletionName(chatID string) string {
	return "deleted-" + chatID
}

func readValue[T any](ctx context.Context, folder Folder, name string) (T, error) {
	var value T
	raw, err := folder.Read(ctx, name)
	if err != nil {
		return value, err
	}
	if err := json.Unmarshal(raw, &value); err != nil {
		return value, fmt.Errorf("%w: %s: %v", conversation.ErrCorrupt, name, err)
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

type catalogueFileData struct {
	Contents json.RawMessage `json:"contents"`
	Checksum [32]byte        `json:"checksum"`
}

// ReadCatalogue checks the commit marker before trusting the derived list.
func (s Store) ReadCatalogue(ctx context.Context) (conversation.Catalogue, error) {
	_, err := s.folder.Read(ctx, pendingFile)
	if err == nil {
		return s.recoverCatalogue(ctx)
	}
	if !errors.Is(err, host.ErrNotExist) {
		return conversation.Catalogue{}, err
	}
	encoded, err := readValue[catalogueFileData](ctx, s.folder, catalogueFile)
	if errors.Is(err, host.ErrNotExist) || errors.Is(err, conversation.ErrCorrupt) {
		return s.recoverCatalogue(ctx)
	}
	if err != nil {
		return conversation.Catalogue{}, err
	}
	var found conversation.Catalogue
	if sha256.Sum256(encoded.Contents) != encoded.Checksum || json.Unmarshal(encoded.Contents, &found) != nil || found.Chats == nil || found.Deleted == nil {
		return s.recoverCatalogue(ctx)
	}
	return found, nil
}

func (s Store) beginWrite(ctx context.Context) error {
	if err := s.folder.Write(ctx, privateFile, []byte("1")); err != nil {
		return err
	}
	return s.folder.Write(ctx, pendingFile, []byte("1"))
}

func (s Store) finishWrite(ctx context.Context, catalogue conversation.Catalogue) error {
	raw, err := json.Marshal(catalogue)
	if err != nil {
		return err
	}
	if err := writeValue(ctx, s.folder, catalogueFile, catalogueFileData{Contents: raw, Checksum: sha256.Sum256(raw)}); err != nil {
		return err
	}
	return s.folder.Delete(ctx, pendingFile)
}

// SaveTurn commits the turn in one file replacement. Its parts are in place before it becomes visible.
func (s Store) SaveTurn(ctx context.Context, catalogue conversation.Catalogue, position int, turn conversation.Turn) error {
	if err := s.beginWrite(ctx); err != nil {
		return err
	}
	if err := s.writeParts(ctx, position, &turn); err != nil {
		return err
	}
	if err := writeValue(ctx, s.folder, getTurnName(turn.Summary.ChatID, position), turn); err != nil {
		return err
	}
	return s.finishWrite(ctx, catalogue)
}

// DeleteChat records the deletion before removing any part of the chat.
func (s Store) DeleteChat(ctx context.Context, catalogue conversation.Catalogue, id string) error {
	if err := s.beginWrite(ctx); err != nil {
		return err
	}
	if err := writeValue(ctx, s.folder, getDeletionName(id), catalogue.Revision); err != nil {
		return err
	}
	if err := s.removeFiles(ctx, id); err != nil {
		return err
	}
	return s.finishWrite(ctx, catalogue)
}

func (s Store) removeFiles(ctx context.Context, id string) error {
	files, err := s.folder.List(ctx)
	if err != nil {
		return err
	}
	for _, file := range files {
		if strings.HasPrefix(file.Name, "turn-"+id+"-") || strings.HasPrefix(file.Name, "part-"+id+"-") {
			if err := s.folder.Delete(ctx, file.Name); err != nil {
				return err
			}
		}
	}
	return nil
}

func parseTurnName(name string) (string, int, bool) {
	value, ok := strings.CutPrefix(name, "turn-")
	if !ok || len(value) != 36+1+16+5 {
		return "", 0, false
	}
	id := value[:36]
	position, err := strconv.Atoi(value[37:53])
	if err != nil || position < 0 || !conversation.IsID(id) || name != getTurnName(id, position) {
		return "", 0, false
	}
	return id, position, true
}
