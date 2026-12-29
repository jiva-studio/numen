package searchquery

import (
	"errors"
	"strconv"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/searchquery"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/source"
)

const (
	warningMeaningStopped        = "searchQuery.meaningStopped"
	warningWordsStopped          = "searchQuery.wordsStopped"
	warningTooManyPassages       = "searchQuery.tooManyPassages"
	warningUnreadableFrontmatter = "searchQuery.unreadableFrontmatter"
	warningFunction              = "searchQuery.functionWarning"
)

type warnings struct {
	list []searchquery.Warning
}

func (w *warnings) add(message string, params map[string]string) {
	w.list = append(w.list, searchquery.Warning{Message: message, Params: params})
}

func getStoppedParams(limit, count, total int) map[string]string {
	return map[string]string{"limit": strconv.Itoa(limit), paramCount: strconv.Itoa(count), "total": strconv.Itoa(total)}
}

func getWordsError(req *searchquery.Evaluation, index int, err error) error {
	if !isInvalidWords(err) {
		return err
	}
	position, _ := findConditionPosition(req.Query.Root, index)
	return &searchquery.ParseError{Problems: []searchquery.Problem{{Position: position, Message: messageInvalidWords}}}
}

func isInvalidWords(err error) bool {
	return errors.Is(err, source.ErrInvalidWords)
}

func findConditionPosition(node searchquery.Node, index int) (searchquery.Position, bool) {
	if node.Operator == searchquery.OperatorLeaf {
		return node.Leaf.Position, node.Leaf.IsChunkLevel() && node.Leaf.ConditionIndex == index
	}
	for _, child := range node.Children {
		if position, found := findConditionPosition(child, index); found {
			return position, true
		}
	}
	return searchquery.StartPosition(), false
}
