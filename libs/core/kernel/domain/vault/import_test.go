package vault_test

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/vault"
)

func TestImportResult_DirectChildren(t *testing.T) {
	result := vault.ImportResult{Imported: []string{"Cover.png", "physics/Cover.png", "physics/deep/Slide.png"}}

	if got := result.ListDirectChildren(""); !slices.Equal(got, []string{"Cover.png"}) {
		t.Errorf("root children = %v", got)
	}
	if got := result.ListDirectChildren("physics"); !slices.Equal(got, []string{"physics/Cover.png"}) {
		t.Errorf("physics children = %v", got)
	}
}

func TestImportResult_DescribeFailures(t *testing.T) {
	full, exists := errors.New("the disk is full"), fmt.Errorf("bring a: %w", vault.ErrAlreadyExists)
	cases := []struct {
		reasons []error
		want    string
		params  map[string]string
	}{
		{nil, "", nil},
		{[]error{full}, "task.importFiles.someFailed", map[string]string{"names": "a"}},
		{[]error{exists, exists}, "task.importFiles.alreadyExists", map[string]string{"names": "a, b"}},
		{[]error{vault.ErrIntoItself}, "task.importFiles.intoItself", map[string]string{"names": "a"}},
		{[]error{vault.ErrNotAFile}, "task.importFiles.notAFile", map[string]string{"names": "a"}},
		{[]error{exists, full}, "task.importFiles.someFailed", map[string]string{"names": "a, b"}},
		{
			[]error{exists, exists, exists, exists, exists}, "task.importFiles.moreFailed",
			map[string]string{"names": "a, b, c", "count": "2"},
		},
	}
	for _, c := range cases {
		var result vault.ImportResult
		for i, why := range c.reasons {
			result.Errors = append(result.Errors, vault.ImportFailure{Name: string(rune('a' + i)), Why: why})
		}
		if got, params := result.DescribeFailures(); got != c.want || !maps.Equal(params, c.params) {
			t.Errorf("DescribeFailures(%v) = %q with %v, want %q with %v", c.reasons, got, params, c.want, c.params)
		}
		if joined := result.JoinFailures(); len(c.reasons) > 0 && !errors.Is(joined, c.reasons[0]) || len(c.reasons) == 0 && joined != nil {
			t.Errorf("JoinFailures() of %v = %v", c.reasons, joined)
		}
	}
}
