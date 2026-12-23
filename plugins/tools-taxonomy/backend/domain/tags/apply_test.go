package tags_test

import (
	"slices"
	"testing"

	"github.com/jiva-studio/numen/plugins/tools-taxonomy/backend/domain/tags"
)

func TestApplyTogglesTags(t *testing.T) {
	for name, c := range map[string]struct {
		current []string
		toggles []string
		want    []string
	}{
		"a tag the note has not is appended":                {current: []string{"Port"}, toggles: []string{"Sea"}, want: []string{"Port", "Sea"}},
		"a tag the note has is removed":                     {current: []string{"Port", "Sea"}, toggles: []string{"Port"}, want: []string{"Sea"}},
		"the other tags keep their order":                   {current: []string{"Port", "Sea", "Quay"}, toggles: []string{"Sea"}, want: []string{"Port", "Quay"}},
		"new tags are appended in the order of the toggles": {current: []string{"Port"}, toggles: []string{"Sea", "Wharf"}, want: []string{"Port", "Sea", "Wharf"}},
		"a tag is set and another is cleared together":      {current: []string{"Port", "Sea"}, toggles: []string{"Port", "Wharf"}, want: []string{"Sea", "Wharf"}},
		"the last tag removed leaves none":                  {current: []string{"Port"}, toggles: []string{"Port"}, want: nil},
		"a note with no tags gets the toggles":              {current: nil, toggles: []string{"Port", "Sea"}, want: []string{"Port", "Sea"}},
		"no toggles leave the tags as they are":             {current: []string{"Port", "Sea"}, toggles: nil, want: []string{"Port", "Sea"}},
		"a toggle in another case removes the tag":          {current: []string{"Port", "Sea"}, toggles: []string{"port"}, want: []string{"Sea"}},
		"a toggle in another Unicode form removes the tag":  {current: []string{"Café"}, toggles: []string{"Café"}, want: nil},
		"a hash in front of a toggle is dropped":            {current: []string{"Port"}, toggles: []string{"#Wharf"}, want: []string{"Port", "Wharf"}},
		"a hash in front of a toggle still finds the tag":   {current: []string{"Port", "Sea"}, toggles: []string{"#Port"}, want: []string{"Sea"}},
		"a nested tag is compared whole":                    {current: []string{"Projects/Web"}, toggles: []string{"projects/web"}, want: nil},
		"a parent of a nested tag is another tag":           {current: []string{"Projects/Web"}, toggles: []string{"Projects"}, want: []string{"Projects/Web", "Projects"}},
		"a toggle that cleans to nothing is ignored":        {current: []string{"Port"}, toggles: []string{"#", "  ", "/"}, want: []string{"Port"}},
		"empty toggle before valid toggle is skipped":       {current: []string{"Port"}, toggles: []string{"#", "Wharf"}, want: []string{"Port", "Wharf"}},
		"a tag keeps the spelling the note has":             {current: []string{"PORT", "Sea"}, toggles: []string{"Wharf"}, want: []string{"PORT", "Sea", "Wharf"}},
		"a new tag is spelled as it is cleaned":             {current: nil, toggles: []string{" #Wharf / Quay "}, want: []string{"Wharf/Quay"}},
	} {
		if got := tags.Apply(c.current, c.toggles); !slices.Equal(got, c.want) {
			t.Errorf("%s: Apply(%q, %q) = %q, want %q", name, c.current, c.toggles, got, c.want)
		}
	}
}

func TestApplyDoesNotModifyItsInput(t *testing.T) {
	current := []string{"Port", "Sea", "Quay"}

	got := tags.Apply(current, []string{"Sea", "Wharf"})

	if !slices.Equal(current, []string{"Port", "Sea", "Quay"}) {
		t.Errorf("the list given is %q, want it unchanged", current)
	}
	if !slices.Equal(got, []string{"Port", "Quay", "Wharf"}) {
		t.Errorf("Apply returned %q, want the tags after the toggles", got)
	}
}

func TestAddAppendsTheTagsTheNoteHasNotAndReportsTheOnesInAnotherSpelling(t *testing.T) {
	for name, c := range map[string]struct {
		current, added, want, conflicting []string
	}{
		"a new tag is appended":                         {current: []string{"Port"}, added: []string{"Sea"}, want: []string{"Port", "Sea"}},
		"a tag the note has in the same spelling stays": {current: []string{"Port"}, added: []string{"Port", " #Port "}, want: []string{"Port"}},
		"a tag in another Unicode form is the same":     {current: []string{"Caf\u00e9"}, added: []string{"Cafe\u0301"}, want: []string{"Caf\u00e9"}},
		"a tag the note has in another case conflicts":  {current: []string{"Port", "Sea"}, added: []string{"port"}, want: []string{"Port", "Sea"}, conflicting: []string{"Port"}},
		"a nested tag in another case conflicts whole":  {current: []string{"Projects/Web"}, added: []string{"Projects/web"}, want: []string{"Projects/Web"}, conflicting: []string{"Projects/Web"}},
		"a nested tag is cleaned and appended":          {current: nil, added: []string{" Projects / Web "}, want: []string{"Projects/Web"}},
		"a parent of a nested tag is another tag":       {current: []string{"Projects/Web"}, added: []string{"Projects"}, want: []string{"Projects/Web", "Projects"}},
		"a tag that cleans to nothing is not added":     {current: []string{"Port"}, added: []string{"#", "/"}, want: []string{"Port"}},
		"a new tag given in two cases is appended once": {current: nil, added: []string{"Sea", "SEA"}, want: []string{"Sea"}},
	} {
		got, conflicting := tags.Add(c.current, c.added)
		if !slices.Equal(got, c.want) || !slices.Equal(conflicting, c.conflicting) {
			t.Errorf("%s: Add(%q, %q) = %q, %q, want %q, %q", name, c.current, c.added, got, conflicting, c.want, c.conflicting)
		}
	}
}

func TestRenameMovesTheTagAndItsNestedTags(t *testing.T) {
	for name, c := range map[string]struct {
		current  []string
		from, to string
		want     []string
	}{
		"the tag keeps its place":                          {current: []string{"Port", "River", "Sea"}, from: "River", to: "Lake", want: []string{"Port", "Lake", "Sea"}},
		"only the case changes":                            {current: []string{"Port", "river"}, from: "river", to: "River", want: []string{"Port", "River"}},
		"the tag is found in any case":                     {current: []string{"RIVER"}, from: "river", to: "River", want: []string{"River"}},
		"the same name gives another spelling that name":   {current: []string{"RIVER"}, from: "River", to: "River", want: []string{"River"}},
		"the new name is cleaned":                          {current: []string{"River"}, from: " #river ", to: " #Water / Lake ", want: []string{"Water/Lake"}},
		"nested tags move and keep their own spelling":     {current: []string{"projects/Web/api", "Projects"}, from: "Projects", to: "Work", want: []string{"Work/Web/api", "Work"}},
		"a tag that begins with the same letters stays":    {current: []string{"ProjectsOld", "Projects"}, from: "Projects", to: "Work", want: []string{"ProjectsOld", "Work"}},
		"a level under another parent stays":               {current: []string{"Archive/Projects"}, from: "Projects", to: "Work", want: []string{"Archive/Projects"}},
		"a nested tag moves without its parent":            {current: []string{"Projects", "Projects/Web/Api"}, from: "Projects/Web", to: "Sites", want: []string{"Projects", "Sites/Api"}},
		"a fold of another length keeps the nested levels": {current: []string{"Stra\u00dfe/Ost"}, from: "STRASSE", to: "Road", want: []string{"Road/Ost"}},
		"a note with both has one, at the first place":     {current: []string{"Port", "River", "Sea", "Lake"}, from: "River", to: "Lake", want: []string{"Port", "Lake", "Sea"}},
		"the tag that was there takes the new spelling":    {current: []string{"lake", "Sea", "River"}, from: "River", to: "Lake", want: []string{"Lake", "Sea"}},
		"nested tags that become one stay once":            {current: []string{"Work/Web", "Projects/Web"}, from: "Projects", to: "Work", want: []string{"Work/Web"}},
		"a tag moved under itself moves once":              {current: []string{"A", "A/C"}, from: "A", to: "A/B", want: []string{"A/B", "A/B/C"}},
		"a tag moved under itself moves the tag there too": {current: []string{"A/B", "A"}, from: "A", to: "A/B", want: []string{"A/B/B", "A/B"}},
		"a tag moved to its parent":                        {current: []string{"A/B", "A/B/C"}, from: "A/B", to: "A", want: []string{"A", "A/C"}},
		"a note without the tag keeps its tags":            {current: []string{"Port", "Sea"}, from: "River", to: "Lake", want: []string{"Port", "Sea"}},
	} {
		given := slices.Clone(c.current)
		if got := tags.Rename(given, c.from, c.to); !slices.Equal(got, c.want) {
			t.Errorf("%s: Rename(%q, %q, %q) = %q, want %q", name, c.current, c.from, c.to, got, c.want)
		}
		if !slices.Equal(given, c.current) {
			t.Errorf("%s: the list given is %q, want it unchanged", name, given)
		}
	}
}

func TestRemoveRemovesTheTagsAndReportsTheMissingOnes(t *testing.T) {
	for name, c := range map[string]struct {
		current, removed, kept, missing []string
	}{
		"a tag in another case is removed":       {current: []string{"Port", "Sea"}, removed: []string{"port"}, kept: []string{"Sea"}, missing: nil},
		"a nested tag under a removed tag stays": {current: []string{"Projects", "Projects/Web"}, removed: []string{"Projects"}, kept: []string{"Projects/Web"}, missing: nil},
		"a nested tag is removed whole":          {current: []string{"Projects/Web"}, removed: []string{"#projects/web"}, kept: []string{}, missing: nil},
		"a tag the note has not is missing":      {current: []string{"Port"}, removed: []string{"Wharf"}, kept: []string{"Port"}, missing: []string{"Wharf"}},
	} {
		kept, missing := tags.Remove(c.current, c.removed)
		if !slices.Equal(kept, c.kept) || !slices.Equal(missing, c.missing) {
			t.Errorf("%s: Remove(%q, %q) = %q, %q, want %q, %q", name, c.current, c.removed, kept, missing, c.kept, c.missing)
		}
	}
}
