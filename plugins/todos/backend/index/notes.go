package index

import (
	"strings"

	"golang.org/x/text/unicode/norm"

	"github.com/jiva-studio/numen/plugins/todos/backend/todo"
)

// notes is the entries of the index with the counts of what their tasks and frontmatter carry. Its
// caller holds the lock of the index.
type notes struct {
	entries  map[string]Entry
	projects counts
	contexts counts
	tags     tagCounts
}

func newNotes() notes {
	return notes{entries: map[string]Entry{}, projects: counts{}, contexts: counts{}, tags: tagCounts{counts: counts{}, spelling: map[string]string{}}}
}

func (n *notes) put(path string, next Entry) {
	n.remove(path)
	next.Tags = NormalizeTags(next.Tags)
	n.entries[path] = next
	n.countFields(next.Tasks, 1)
	n.tags.add(next.Tags, 1)
}

func (n *notes) remove(path string) {
	known, isKnown := n.entries[path]
	if !isKnown {
		return
	}
	n.countFields(known.Tasks, -1)
	n.tags.add(known.Tags, -1)
	delete(n.entries, path)
}

func (n *notes) countFields(tasks []todo.Task, step int) {
	for _, task := range tasks {
		n.projects.add(task.Projects, step)
		n.contexts.add(task.Contexts, step)
	}
}

// counts is how many times each name is carried.
type counts map[string]int

func (c counts) add(names []string, step int) {
	for _, name := range names {
		c[name] += step
		if c[name] <= 0 {
			delete(c, name)
		}
	}
}

// tagCounts counts the tags case-insensitively, and keeps for each the spelling that sorts first.
type tagCounts struct {
	counts   counts
	spelling map[string]string
}

func (t tagCounts) add(tags []string, step int) {
	for _, tag := range tags {
		key := strings.ToLower(tag)
		t.counts[key] += step
		if t.counts[key] <= 0 {
			delete(t.counts, key)
			delete(t.spelling, key)
		} else if spelled, isSpelled := t.spelling[key]; !isSpelled || tag < spelled {
			t.spelling[key] = tag
		}
	}
}

// NormalizeTags returns the tags in NFC with the repeats dropped case-insensitively, the first
// spelling of each kept.
func NormalizeTags(typed []string) []string {
	var tags []string
	seen := map[string]bool{}
	for _, one := range typed {
		tag := norm.NFC.String(one)
		key := strings.ToLower(tag)
		if !seen[key] {
			seen[key] = true
			tags = append(tags, tag)
		}
	}
	return tags
}
