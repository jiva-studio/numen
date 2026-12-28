package reasoning

import (
	"slices"
	"testing"
)

func TestTheTitleIsSplitIntoNameAndLevel(t *testing.T) {
	cases := []struct{ title, name, level string }{
		{"Gemini 3.8 Flash (High)", "Gemini 3.8 Flash", "high"},
		{"  Model (Extra) (XHigh) ", "Model (Extra)", "xhigh"},
		{"M(High)", "M", "high"},
		{"Gemini (Highx", "Gemini (Highx", ""},
		{"Model (Preview)", "Model (Preview)", ""},
		{"(High)", "(High)", ""},
		{"Plain", "Plain", ""},
	}
	for _, one := range cases {
		name, level := SplitTitle(one.title)
		if name != one.name || level != one.level {
			t.Errorf("%q split into %q and %q, want %q and %q", one.title, name, level, one.name, one.level)
		}
	}
}

func listing() []ListedModel {
	return []ListedModel{
		{"flash-high", "Flash 3 (High)"},
		{"flash-medium", "Flash 3 (Medium)"},
		{"flash-low", "Flash 3 (Low)"},
		{"oss-medium", "OSS 120B (Medium)"},
		{"solo", "Solo"},
	}
}

func TestModelsListedOncePerLevelFoldIntoOneFamily(t *testing.T) {
	got := GroupFamilies(listing())
	if len(got) != 3 {
		t.Fatalf("got %d families, want 3: %v", len(got), got)
	}
	flash := got[0]
	if flash.Name != "flash" || flash.Title != "Flash 3" || flash.Default != "medium" {
		t.Errorf("the family is %+v", flash)
	}
	names := []string{}
	for _, one := range flash.Levels {
		names = append(names, one.Name+":"+one.Title)
	}
	if want := []string{"low:reasoning.low", "medium:reasoning.medium", "high:reasoning.high"}; !slices.Equal(names, want) {
		t.Errorf("the levels are %v, want %v", names, want)
	}
	if got[1].Name != "oss-medium" || got[1].Title != "OSS 120B (Medium)" || len(got[1].Levels) != 0 {
		t.Errorf("a model of one level stays as listed: %+v", got[1])
	}
	if got[2].Name != "solo" || len(got[2].Levels) != 0 {
		t.Errorf("a model of no level stays as listed: %+v", got[2])
	}
}

func TestTheFamilyNameFallsBackToTheFirstListedName(t *testing.T) {
	got := GroupFamilies([]ListedModel{{"alpha", "M (Low)"}, {"beta", "M (High)"}})
	if got[0].Name != "alpha" || got[0].GetVariant("high") != "beta" {
		t.Errorf("got %+v", got[0])
	}
	mismatched := GroupFamilies([]ListedModel{{"alpha-low", "M (Low)"}, {"beta-high", "M (High)"}})
	if mismatched[0].Name != "alpha-low" {
		t.Errorf("mismatched prefix family name = %q, want alpha-low", mismatched[0].Name)
	}
	emptyPrefix := GroupFamilies([]ListedModel{{"-low", "M (Low)"}, {"-high", "M (High)"}})
	if emptyPrefix[0].Name != "-low" {
		t.Errorf("empty prefix family name = %q, want -low", emptyPrefix[0].Name)
	}
	unleveled := GroupFamilies([]ListedModel{{"a", "Plain"}, {"b", "Plain"}})
	if len(unleveled) != 2 || unleveled[0].Name != "a" || unleveled[1].Name != "b" {
		t.Errorf("unleveled models folded into %+v, want two separate families", unleveled)
	}
}

func TestAChosenLevelResolvesToTheListedModel(t *testing.T) {
	families := GroupFamilies(listing())
	cases := []struct{ model, level, want string }{
		{"flash", "low", "flash-low"},
		{"flash", "high", "flash-high"},
		{"flash", "", "flash-medium"},
		{"flash", "ultra", "flash-medium"},
		{"flash-high", "low", "flash-high"},
		{"solo", "high", "solo"},
		{"oss-medium", "low", "oss-medium"},
		{"unknown", "low", "unknown"},
	}
	for _, one := range cases {
		if got := ResolveModel(families, one.model, one.level); got != one.want {
			t.Errorf("model %q at %q resolves to %q, want %q", one.model, one.level, got, one.want)
		}
	}
}

func TestTheFamilyIsAvailableWithItsLevelsAndDefault(t *testing.T) {
	got := GroupFamilies(listing())[0]
	if len(got.Levels) != 3 || got.Default != "medium" || got.Name != "flash" {
		t.Errorf("got %v", got)
	}
}

func TestLevelHelpers(t *testing.T) {
	levels := NewLevels("max", "minimal", "low", "xhigh", "weird")
	Sort(levels)
	if levels[0].Name != "minimal" || levels[1].Name != "low" || levels[2].Name != "xhigh" || levels[4].Name != "weird" {
		t.Errorf("sorted %v", levels)
	}
	if levels[2].Title != "reasoning.xhigh" || levels[4].Title != "weird" {
		t.Errorf("titles %q and %q", levels[2].Title, levels[4].Title)
	}
	if NewLevel("  XHigh ").Name != "xhigh" || NewLevel("  High ").Title != "reasoning.high" {
		t.Error("NewLevel did not normalize case and whitespace")
	}
	if GetDefault(levels) != "minimal" || GetDefault(nil) != "" || GetDefault(NewLevels("high", "medium")) != "medium" {
		t.Error("the default is wrong")
	}
	if Normalize(levels, "max") != "max" || Normalize(levels, "none") != "minimal" {
		t.Error("the normalized level is wrong")
	}
	if NewLevel("").Title != "" {
		t.Error("empty input")
	}
}

func TestResolveModel_FamilyWithoutLevelUsesDefaultLevel(t *testing.T) {
	families := GroupFamilies([]ListedModel{
		{"gemini-3.8-flash-high", "Gemini 3.8 Flash (High)"},
		{"gemini-3.8-flash-medium", "Gemini 3.8 Flash (Medium)"},
		{"gemini-3.8-flash-low", "Gemini 3.8 Flash (Low)"},
	})
	if got := ResolveModel(families, "gemini-3.8-flash", ""); got != "gemini-3.8-flash-medium" {
		t.Errorf("resolved to %q", got)
	}
}
