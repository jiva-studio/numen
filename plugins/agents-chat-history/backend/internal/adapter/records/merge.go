package records

import (
	"context"
	"errors"
	"maps"
	"slices"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/domain/conversation"
)

// chatFiles are the files of one chat: its runs by whether the turn is finished, and whether it has a name.
type chatFiles struct {
	finished map[string]bool
	pending  map[string]bool
	hasName  bool
}

func (f chatFiles) listRuns() []string {
	runs := maps.Clone(f.finished)
	maps.Copy(runs, f.pending)
	return slices.Sorted(maps.Keys(runs))
}

// listFinishedPending returns the runs whose pending turn was finished and not removed.
func (f chatFiles) listFinishedPending() []string {
	var runs []string
	for _, run := range slices.Sorted(maps.Keys(f.pending)) {
		if f.finished[run] {
			runs = append(runs, run)
		}
	}
	return runs
}

func (f chatFiles) isListOf(chat conversation.Chat) bool {
	runs := make([]string, len(chat.Turns))
	for i, ref := range chat.Turns {
		runs[i] = ref.RunID
	}
	slices.Sort(runs)
	return slices.Equal(runs, f.listRuns())
}

func (s Store) listChats(ctx context.Context) (map[string]chatFiles, error) {
	files, err := s.folder.List(ctx)
	if err != nil {
		return nil, err
	}
	chats := map[string]chatFiles{}
	for _, file := range files {
		found, isChat := parseFileName(file.Name)
		if !isChat {
			continue
		}
		chat, isKnown := chats[found.chatID]
		if !isKnown {
			chat = chatFiles{finished: map[string]bool{}, pending: map[string]bool{}, hasName: false}
		}
		switch {
		case found.isPending:
			chat.pending[found.key] = true
		case found.key == nameKey:
			chat.hasName = true
		default:
			chat.finished[found.key] = true
		}
		chats[found.chatID] = chat
	}
	maps.DeleteFunc(chats, func(_ string, chat chatFiles) bool { return len(chat.finished)+len(chat.pending) == 0 })
	return chats, nil
}

// mergeFiles brings the catalog to the files of the vault, which another device or an interrupted write changed.
func (s Store) mergeFiles(ctx context.Context, catalog conversation.Catalog) (conversation.Catalog, error) {
	files, err := s.listChats(ctx)
	if err != nil {
		return conversation.Catalog{}, err
	}
	before := catalog.Revision
	for _, id := range slices.Sorted(maps.Keys(files)) {
		if err := s.mergeChat(ctx, &catalog, id, files[id]); err != nil {
			return conversation.Catalog{}, err
		}
	}
	for _, id := range slices.Sorted(maps.Keys(catalog.Chats)) {
		if _, exists := files[id]; !exists {
			catalog.RemoveChat(id)
		}
	}
	if catalog.Revision == before {
		return catalog, nil
	}
	if before == 0 {
		catalog = moveRevisions(catalog)
	}
	if err := s.writeCatalog(ctx, encodeCatalog(catalog)); err != nil {
		return conversation.Catalog{}, err
	}
	return catalog, s.deleteFinishedPending(ctx, files)
}

func (s Store) mergeChat(ctx context.Context, catalog *conversation.Catalog, id string, files chatFiles) error {
	name, err := s.readName(ctx, id, files.hasName)
	if err != nil {
		return err
	}
	chat, isKnown := catalog.Chats[id]
	isFinished := len(files.listFinishedPending()) > 0
	if isKnown && !isFinished && files.isListOf(chat) && chat.SetName(name).IsSame(chat) {
		return nil
	}
	turns, err := s.readTurns(ctx, id, files)
	if err != nil || len(turns) == 0 {
		return err
	}
	built := conversation.BuildChat(turns, name)
	if isKnown && !isFinished && built.IsSame(chat) {
		return nil
	}
	if !built.HasTurnsOf(chat) {
		catalog.RemoveChat(id)
	}
	catalog.PutChat(built)
	return nil
}

func (s Store) readTurns(ctx context.Context, id string, files chatFiles) ([]conversation.Turn, error) {
	runs := files.listRuns()
	turns := make([]conversation.Turn, 0, len(runs))
	for _, run := range runs {
		turn, err := s.ReadTurn(ctx, id, run)
		switch {
		case errors.Is(err, conversation.ErrCorrupt):
			s.ReportSkipped(id, err)
		case errors.Is(err, host.ErrNotExist):
			s.RequestMerge()
		case err != nil:
			return nil, err
		default:
			turns = append(turns, turn)
		}
	}
	return turns, nil
}

func (s Store) readName(ctx context.Context, id string, hasName bool) (conversation.Name, error) {
	var none conversation.Name
	if !hasName {
		return none, nil
	}
	name, err := readValue[storedName](ctx, s.folder, getFinishedName(id, nameKey))
	switch {
	case errors.Is(err, conversation.ErrCorrupt):
		s.ReportSkipped(id, err)
		return none, nil
	case errors.Is(err, host.ErrNotExist):
		return none, nil
	}
	return conversation.Name(name), err
}

func (s Store) deleteFinishedPending(ctx context.Context, files map[string]chatFiles) error {
	for id, chat := range files {
		for _, run := range chat.listFinishedPending() {
			if err := s.deleteFile(ctx, getPendingName(id, run)); err != nil {
				return err
			}
		}
	}
	return nil
}

// moveRevisions starts the revisions of a catalog built from the files after those of the one it replaces, which
// grew by one for each change.
func moveRevisions(catalog conversation.Catalog) conversation.Catalog {
	var start uint64
	for _, chat := range catalog.Chats {
		if modified := chat.Summary.LastModifiedAt.UnixMilli(); modified > 0 {
			start = max(start, uint64(modified))
		}
	}
	catalog.Revision += start
	for id, chat := range catalog.Chats {
		chat.Summary.Revision += start
		catalog.Chats[id] = chat
	}
	return catalog
}
