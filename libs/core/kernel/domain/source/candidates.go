package source

import (
	"path"
	"slices"

	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

// Candidates keeps a bounded prefix of an ordered ranking. The sources of a plugin group
// share one group, and each note or file is its own group. A result of a new group can
// take the last slot a repeated group holds. Candidates retain their original order.
type Candidates[T any] struct {
	limit    int
	groups   map[string]struct{}
	repeated []int
	items    []T
}

func NewCandidates[T any](limit int, kinds []domain.SourceKind) *Candidates[T] {
	out := &Candidates[T]{limit: limit}
	if limit > 1 && slices.Contains(kinds, domain.KindPlugin) {
		out.groups = make(map[string]struct{})
	}
	return out
}

// GetRowLimit leaves the ordered stream open while a new group can enter it.
func (c *Candidates[T]) GetRowLimit() int {
	if c.groups != nil {
		return -1
	}
	return c.limit
}

// Add reports whether a later result can still enter the candidate set.
func (c *Candidates[T]) Add(sourcePath string, item T) bool {
	if c.groups == nil {
		if len(c.items) == c.limit {
			return false
		}
		c.items = append(c.items, item)
		return len(c.items) != c.limit
	}
	group := getGroup(sourcePath)
	_, repeated := c.groups[group]
	c.groups[group] = struct{}{}
	if len(c.items) == c.limit {
		if repeated {
			return true
		}
		if len(c.repeated) == 0 {
			return false
		}
		last := len(c.repeated) - 1
		at := c.repeated[last]
		c.repeated = c.repeated[:last]
		c.items = slices.Delete(c.items, at, at+1)
	}
	if repeated {
		c.repeated = append(c.repeated, len(c.items))
	}
	c.items = append(c.items, item)
	return len(c.items) < c.limit || len(c.repeated) > 0
}

func getGroup(sourcePath string) string {
	if _, ok := ParsePluginPath(sourcePath); ok {
		return path.Dir(sourcePath)
	}
	return sourcePath
}

func (c *Candidates[T]) GetItems() []T { return c.items }
