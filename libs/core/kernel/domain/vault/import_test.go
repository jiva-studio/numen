package vault_test

import (
	"errors"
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
	why := errors.New("exists")
	cases := []struct {
		names  []string
		want   string
		params map[string]string
	}{
		{nil, "", nil},
		{[]string{"a"}, "a: exists", nil},
		{
			[]string{"a", "b", "c", "d", "e"}, "task.importFiles.moreFailed",
			map[string]string{"failures": "a: exists; b: exists; c: exists", "count": "2"},
		},
	}
	for _, c := range cases {
		var result vault.ImportResult
		for _, name := range c.names {
			result.Errors = append(result.Errors, vault.ImportFailure{Name: name, Why: why})
		}
		if got, params := result.DescribeFailures(); got != c.want || !maps.Equal(params, c.params) {
			t.Errorf("DescribeFailures(%v) = %q with %v, want %q with %v", c.names, got, params, c.want, c.params)
		}
	}
}
