package records

import (
	"context"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/domain/conversation"
)

const partSize = 64 * 1024

func getPartName(id string, position, part int) string {
	return fmt.Sprintf("part-%s-%016d-%016d.txt", id, position, part)
}

// writeParts freezes complete prefixes. Only the last part is rewritten as text arrives.
func (s Store) writeParts(ctx context.Context, position int, turn *conversation.Turn) error {
	for len(turn.Answer) > partSize {
		end := partSize
		for !utf8.RuneStart(turn.Answer[end]) {
			end--
		}
		name := getPartName(turn.Summary.ChatID, position, turn.Parts)
		if err := s.folder.Write(ctx, name, []byte(turn.Answer[:end])); err != nil {
			return err
		}
		turn.Parts++
		turn.Answer = turn.Answer[end:]
	}
	return nil
}

// ReadTurn reads the header and its current tail. A transcript read also loads the complete prefixes.
func (s Store) ReadTurn(ctx context.Context, id string, position int, includeParts bool) (conversation.Turn, error) {
	turn, err := readValue[conversation.Turn](ctx, s.folder, getTurnName(id, position))
	if err != nil {
		return conversation.Turn{}, err
	}
	if turn.Summary.ChatID != id || turn.Parts < 0 || !conversation.IsID(turn.Reference.RunID) ||
		!conversation.IsID(turn.Reference.QuestionID) || !conversation.IsID(turn.Reference.AnswerID) {
		return conversation.Turn{}, conversation.ErrCorrupt
	}
	if !includeParts || turn.Parts == 0 {
		return turn, nil
	}
	return s.readParts(ctx, position, turn)
}

func (s Store) readParts(ctx context.Context, position int, turn conversation.Turn) (conversation.Turn, error) {
	var answer strings.Builder
	for i := range turn.Parts {
		data, err := s.folder.Read(ctx, getPartName(turn.Summary.ChatID, position, i))
		if err != nil {
			return conversation.Turn{}, err
		}
		if len(data) > partSize || !utf8.Valid(data) {
			return conversation.Turn{}, conversation.ErrCorrupt
		}
		answer.Write(data)
	}
	answer.WriteString(turn.Answer)
	turn.Answer = answer.String()
	return turn, nil
}
