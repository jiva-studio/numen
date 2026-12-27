package searchfunction_test

import (
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/catalog/searchfunction"
)

func newRhymes(change func(*searchfunction.Function)) searchfunction.Function {
	f := searchfunction.Function{
		Name:        "rhymes",
		Args:        []searchfunction.Arg{{Name: "word", Type: searchfunction.ArgString}},
		Level:       searchfunction.LevelDocument,
		Description: "notes that rhyme with a word",
		Example:     `rhymes("moon")`,
	}
	if change != nil {
		change(&f)
	}
	return f
}

func newSet(functions ...searchfunction.Function) searchfunction.Set {
	return searchfunction.Set{Version: searchfunction.SupportedVersion, Functions: functions}
}

func withName(name string) searchfunction.Function {
	return newRhymes(func(f *searchfunction.Function) { f.Name, f.Example = name, name+"()" })
}

func withArgs(args ...searchfunction.Arg) searchfunction.Function {
	return newRhymes(func(f *searchfunction.Function) { f.Args = args })
}

func withLevel(level searchfunction.Level) searchfunction.Function {
	return newRhymes(func(f *searchfunction.Function) { f.Level = level })
}

func withDescription(text string) searchfunction.Function {
	return newRhymes(func(f *searchfunction.Function) { f.Description = text })
}

func TestAFunctionThatFollowsTheRulesHasNoIssue(t *testing.T) {
	for name, set := range map[string]searchfunction.Set{
		"no functions under any version": {Version: 7},
		"two functions":                  newSet(newRhymes(nil), withName("echoes2")),
		"no arguments":                   newSet(withArgs()),
		"an argument of each type": newSet(withArgs(
			searchfunction.Arg{Name: "word", Type: searchfunction.ArgString},
			searchfunction.Arg{Name: "count", Type: searchfunction.ArgInt},
			searchfunction.Arg{Name: "exact", Type: searchfunction.ArgBool},
		)),
		"a name of the greatest length":        newSet(withName(strings.Repeat("a", 64))),
		"a description of the greatest length": newSet(withDescription(strings.Repeat("d", 300))),
	} {
		if issues := searchfunction.ListIssues(set); len(issues) != 0 {
			t.Errorf("%s: issues = %v, want none", name, issues)
		}
	}
}

func TestAFunctionThatBreaksARuleHasOneIssueNamingTheRule(t *testing.T) {
	const description = `"rhymes" needs a description of one line of 1 to 300 bytes`
	for name, c := range map[string]struct {
		set  searchfunction.Set
		want string
	}{
		"another schema version":        {searchfunction.Set{Version: 2, Functions: []searchfunction.Function{newRhymes(nil)}}, "schema version 2 is not supported"},
		"no name":                       {newSet(withName("")), `name "" is not a lowercase letter`},
		"a name with a dash":            {newSet(withName("rhy-mes")), `name "rhy-mes" is not a lowercase letter`},
		"a name with a capital first":   {newSet(withName("Rhymes")), `name "Rhymes" is not a lowercase letter`},
		"a name that is too long":       {newSet(withName(strings.Repeat("a", 65))), "is not a lowercase letter"},
		"a name declared twice":         {newSet(newRhymes(nil), newRhymes(nil)), `"rhymes" is declared twice`},
		"an argument name with a space": {newSet(withArgs(searchfunction.Arg{Name: "a word", Type: searchfunction.ArgString})), `"rhymes" has an argument name "a word"`},
		"an argument named twice": {newSet(withArgs(
			searchfunction.Arg{Name: "word", Type: searchfunction.ArgString},
			searchfunction.Arg{Name: "word", Type: searchfunction.ArgInt},
		)), `"rhymes" names the argument "word" twice`},
		"an unknown argument type":             {newSet(withArgs(searchfunction.Arg{Name: "word", Type: "float"})), `"rhymes" has an argument of type "float"`},
		"a chunk level":                        {newSet(withLevel(searchfunction.LevelChunk)), `"rhymes": chunk-level search functions are not supported`},
		"an unknown level":                     {newSet(withLevel("vault")), `"rhymes" has the level "vault"; the level is document`},
		"no description":                       {newSet(withDescription("")), description},
		"a blank description":                  {newSet(withDescription("  ")), description},
		"a description that is too long":       {newSet(withDescription(strings.Repeat("d", 301))), description},
		"a description of two lines":           {newSet(withDescription("notes\nthat rhyme")), description},
		"a description with a carriage return": {newSet(withDescription("notes\rthat rhyme")), description},
		"an example without the call":          {newSet(newRhymes(func(f *searchfunction.Function) { f.Example = "moon" })), `"rhymes" needs an example that calls it`},
	} {
		issues := searchfunction.ListIssues(c.set)
		if len(issues) != 1 || !strings.Contains(issues[0].Error(), c.want) {
			t.Errorf("%s: issues = %v, want one naming %q", name, issues, c.want)
		}
	}
}

func TestEveryBrokenRuleOfEveryFunctionIsReported(t *testing.T) {
	broken := newRhymes(func(f *searchfunction.Function) { f.Description, f.Example = "", "" })

	if issues := searchfunction.ListIssues(newSet(broken, withName("rhy-mes"))); len(issues) != 3 {
		t.Errorf("issues = %v, want 3", issues)
	}
}
