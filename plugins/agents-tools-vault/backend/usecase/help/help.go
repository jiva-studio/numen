// Package help finds and reads the topics of the help of the installed plugins.
package help

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/plugins/agents-tools-vault/backend/ports"
)

const (
	// MaxMatches is the most topics a query returns.
	MaxMatches = 10
	// PageSize is the most topics a page of the list of all topics holds.
	PageSize = 50

	minWordLength = 3
	// A word found in more than one topic of each commonWordShare tells no topic apart.
	commonWordShare = 4
)

// UseCase finds and reads help topics.
type UseCase struct {
	source ports.HelpSource
}

// New creates a UseCase that asks source on every call and stores nothing.
func New(source ports.HelpSource) *UseCase {
	return &UseCase{source: source}
}

// Result is the topics a query finds, or one page of all topics. IsEveryTopic is set for such a
// page: the query is empty or matches none.
type Result struct {
	Topics       []host.HelpTopic
	IsEveryTopic bool
	Total        int
	NextOffset   int
}

// Search returns at most MaxMatches topics that match the query, best first. With an empty query,
// and with one that matches no topic, it returns the page of all topics that begins at offset.
func (u *UseCase) Search(ctx context.Context, query string, offset int) (Result, error) {
	if offset < 0 {
		return Result{}, errors.New("offset must not be negative")
	}
	topics, err := u.source.ListHelpTopics(ctx)
	if err != nil {
		return Result{}, err
	}
	if matches := rank(topics, query); len(matches) > 0 {
		return Result{Topics: matches[:min(len(matches), MaxMatches)], IsEveryTopic: false, Total: 0, NextOffset: 0}, nil
	}
	from := min(offset, len(topics))
	to := from + min(PageSize, len(topics)-from)
	next := 0
	if to < len(topics) {
		next = to
	}
	return Result{Topics: topics[from:to], IsEveryTopic: true, Total: len(topics), NextOffset: next}, nil
}

// Read returns the topic with the id "<plugin id>/<topic id>" and its text.
func (u *UseCase) Read(ctx context.Context, id string) (host.HelpText, error) {
	pluginID, topicID, isPair := strings.Cut(id, "/")
	if !isPair {
		return host.HelpText{}, newUnknownTopicError(id)
	}
	text, err := u.source.ReadHelpTopic(ctx, pluginID, topicID)
	if errors.Is(err, host.ErrNotExist) {
		return host.HelpText{}, newUnknownTopicError(id)
	}
	return text, err
}

func newUnknownTopicError(id string) error {
	return fmt.Errorf("no help topic has the id %q: an id is <plugin id>/<topic id>", id)
}

type match struct {
	topic        host.HelpTopic
	words        int
	wordsInTitle int
}

func rank(topics []host.HelpTopic, query string) []host.HelpTopic {
	matches := make([]match, len(topics))
	titles := make([][]string, len(topics))
	texts := make([][]string, len(topics))
	for i, topic := range topics {
		matches[i] = match{topic: topic, words: 0, wordsInTitle: 0}
		titles[i] = splitWords(topic.Title)
		texts[i] = slices.Concat(titles[i], splitWords(topic.Description))
	}
	for _, word := range listQueryWords(query) {
		countWord(matches, titles, texts, word)
	}
	matches = slices.DeleteFunc(matches, func(one match) bool { return one.words == 0 })
	slices.SortStableFunc(matches, func(a, b match) int {
		return cmp.Or(cmp.Compare(b.words, a.words), cmp.Compare(b.wordsInTitle, a.wordsInTitle))
	})
	ranked := make([]host.HelpTopic, len(matches))
	for i, one := range matches {
		ranked[i] = one.topic
	}
	return ranked
}

func listQueryWords(query string) []string {
	words := splitWords(query)
	slices.Sort(words)
	return slices.DeleteFunc(slices.Compact(words), func(word string) bool {
		return utf8.RuneCountInString(word) < minWordLength
	})
}

func countWord(matches []match, titles, texts [][]string, word string) {
	var found []int
	for i := range matches {
		if hasPrefixedWord(texts[i], word) {
			found = append(found, i)
		}
	}
	if len(found)*commonWordShare > len(matches) {
		return
	}
	for _, i := range found {
		matches[i].words++
		if hasPrefixedWord(titles[i], word) {
			matches[i].wordsInTitle++
		}
	}
}

func splitWords(text string) []string {
	return strings.FieldsFunc(strings.ToLower(text), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
}

func hasPrefixedWord(words []string, prefix string) bool {
	return slices.ContainsFunc(words, func(word string) bool { return strings.HasPrefix(word, prefix) })
}
