package manifest_test

import (
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"

	. "github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

const recognizeAutomatically = "config.org.example.scans.recognizeAutomatically == true"

func eventsOf(names ...string) ActivationEvents {
	events := make(ActivationEvents, 0, len(names))
	for _, name := range names {
		events = append(events, ActivationEvent{Event: name})
	}
	return events
}

func TestIndexChangedAndFilesChangedAreTheActivationEventsAPluginDeclares(t *testing.T) {
	if got := ListPluginActivationEvents(); !slices.Equal(got, []string{"onIndexChanged", "onFilesChanged"}) {
		t.Errorf("activation events = %v, want [onIndexChanged onFilesChanged]", got)
	}
}

func TestAPluginOnIndexChangedIsActivatedByTheIndexChangeOfAnyVault(t *testing.T) {
	m := Manifest{ID: "a.b", ActivationEvents: eventsOf(ActivationEventIndexChanged)}
	for _, event := range []string{"onIndexChanged", "onIndexChanged:01VAULT"} {
		if !m.ActivationEvents.IsActivatedBy(event) {
			t.Errorf("%q does not activate the plugin", event)
		}
	}
	for _, event := range []string{"", "*", "onIndexChanged:", "onIndex", "onIndex:01VAULT"} {
		if m.ActivationEvents.IsActivatedBy(event) {
			t.Errorf("%q activates the plugin", event)
		}
	}
}
func TestAPluginIsActivatedByTheVaultEventsItDeclaresOnly(t *testing.T) {
	m := Manifest{ID: "a.b", ActivationEvents: eventsOf(ActivationEventFilesChanged)}
	if !m.ActivationEvents.IsActivatedBy("onFilesChanged:vault-1") || !m.ActivationEvents.IsActivatedBy("onFilesChanged") {
		t.Error("the declared event does not activate the plugin")
	}
	for _, event := range []string{"onFilesChanged:", "onIndexChanged:vault-1", "onFilesChangedX:vault-1"} {
		if m.ActivationEvents.IsActivatedBy(event) {
			t.Errorf("%q activates the plugin", event)
		}
	}
	if eventsOf("onCommand").IsActivatedBy("onCommand:run") {
		t.Error("an event no host emits activates the plugin")
	}
}

func TestFilesChangedMaskSelectsMatchingTypes(t *testing.T) {
	m := Manifest{ID: "a.b", ActivationEvents: eventsOf("onFilesChanged:image/*", "onFilesChanged:application/pdf")}
	if !m.ActivationEvents.IsActivatedBy("onFilesChanged:vault-1") {
		t.Error("the masked event does not activate the plugin")
	}
	isTakingImages := m.ActivationEvents.IsTakingFileTypes([]domain.FileType{{Content: "text/markdown"}, {Content: "image/png"}})
	if !isTakingImages || !m.ActivationEvents.IsTakingFileTypes([]domain.FileType{{Content: "application/pdf"}}) {
		t.Error("the plugin ignores a type its masks match")
	}
	if m.ActivationEvents.IsTakingFileTypes([]domain.FileType{{Content: "text/markdown"}, {Content: "audio/mpeg"}}) {
		t.Error("the plugin takes types no mask matches")
	}
	if !eventsOf("onFilesChanged").IsTakingFileTypes([]domain.FileType{{Content: "text/markdown"}}) {
		t.Error("a bare event does not take every type")
	}
	if !eventsOf("onIndexChanged").IsTakingFileTypes([]domain.FileType{{Content: "text/markdown"}}) {
		t.Error("a plugin with no files event filters its feed")
	}
	for _, declared := range []string{"onFilesChanged:", "onFilesChanged:image", "onFilesChanged:note:", "onFilesChanged:note:two words", "onIndexChanged:image/*"} {
		issues := eventsOf(declared).ListIssues()
		if !slices.ContainsFunc(issues, func(issue error) bool { return errors.Is(issue, ErrInvalidActivationEvent) }) {
			t.Errorf("%q is a valid activation event", declared)
		}
	}
}

func TestFilesChangedMasksSelectNoteTypesAndContentTypes(t *testing.T) {
	m := Manifest{ID: "a.b", ActivationEvents: eventsOf("onFilesChanged:note:link", "onFilesChanged:image/png")}
	if !m.ActivationEvents.IsActivatedBy("onFilesChanged:vault-1") {
		t.Fatal("masked event did not match the vault event")
	}
	for file, want := range map[domain.FileType]bool{
		{Content: "text/markdown", Note: "link"}:          true,
		{Content: "text/markdown", Note: domain.TypeNote}: false,
		{Content: "image/png"}:                            true,
		{Content: "image/jpeg"}:                           false,
	} {
		if got := m.ActivationEvents.IsTakingFileTypes([]domain.FileType{file}); got != want {
			t.Errorf("takes %+v = %v, want %v", file, got, want)
		}
	}
}

func TestAGatedMaskStillSelectsTheRowsOfTheFileChangeFeed(t *testing.T) {
	m := Manifest{ID: "a.b", ActivationEvents: []ActivationEvent{{Event: "onFilesChanged:application/pdf", When: recognizeAutomatically}}}
	if !m.ActivationEvents.IsActivatedBy("onFilesChanged:vault-1") {
		t.Error("a gated event does not match the vault event")
	}
	if !m.ActivationEvents.IsTakingFileTypes([]domain.FileType{{Content: "application/pdf"}}) {
		t.Error("a gated mask drops the rows of its type from the feed")
	}
	if m.ActivationEvents.IsTakingFileTypes([]domain.FileType{{Content: "text/markdown"}}) {
		t.Error("a gated mask takes a type it does not match")
	}
}

func TestListActivationEventsMatchesTheChangedTypes(t *testing.T) {
	pdf := ActivationEvent{Event: "onFilesChanged:application/pdf", When: recognizeAutomatically}
	images := ActivationEvent{Event: "onFilesChanged:image/*", When: recognizeAutomatically}
	notes := ActivationEvent{Event: "onFilesChanged:text/markdown"}
	index := ActivationEvent{Event: ActivationEventIndexChanged}
	m := Manifest{ID: "a.b", ActivationEvents: []ActivationEvent{pdf, images, notes, index}}

	for name, tc := range map[string]struct {
		event      string
		types      []domain.FileType
		isFiltered bool
		want       []ActivationEvent
	}{
		"a pdf":                         {"onFilesChanged:vault-1", []domain.FileType{{Content: "application/pdf"}}, true, []ActivationEvent{pdf}},
		"a note and an image":           {"onFilesChanged:vault-1", []domain.FileType{{Content: "text/markdown"}, {Content: "image/png"}}, true, []ActivationEvent{images, notes}},
		"a type no mask takes":          {"onFilesChanged:vault-1", []domain.FileType{{Content: "audio/mpeg"}}, true, nil},
		"the files event without types": {"onFilesChanged:vault-1", nil, false, []ActivationEvent{pdf, images, notes}},
		"the index event":               {"onIndexChanged:vault-1", nil, false, []ActivationEvent{index}},
		"an event it does not declare":  {"onCommand:run", nil, false, nil},
	} {
		if got := m.ActivationEvents.ListMatching(tc.event, tc.types, tc.isFiltered); len(got)+len(tc.want) > 0 && !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%s: activation events = %+v, want %+v", name, got, tc.want)
		}
	}
}

func TestListActivationEventsLetsABareFilesEventTakeEveryType(t *testing.T) {
	bare := ActivationEvent{Event: ActivationEventFilesChanged, When: recognizeAutomatically}
	m := Manifest{ID: "a.b", ActivationEvents: []ActivationEvent{bare}}
	if got := m.ActivationEvents.ListMatching("onFilesChanged:vault-1", []domain.FileType{{Content: "audio/mpeg"}}, true); !reflect.DeepEqual(got, []ActivationEvent{bare}) {
		t.Errorf("activation events = %+v, want [%+v]", got, bare)
	}
}

func TestAnActivationConditionOverConfigIsValid(t *testing.T) {
	m := Manifest{ID: "a.b", Name: "A", Version: "2026.12.2", Backend: Backend{Entrypoint: "bin/a"}, ActivationEvents: []ActivationEvent{
		{Event: "onFilesChanged:application/pdf", When: recognizeAutomatically},
		{Event: ActivationEventIndexChanged, When: "config.app.language == 'en'"},
	}}
	if issues := m.ActivationEvents.ListIssues(); len(issues) != 0 {
		t.Errorf("issues = %v, want none", issues)
	}
}

func TestAnActivationConditionThatIsNoConditionOverConfigIsRefused(t *testing.T) {
	for name, condition := range map[string]string{
		"a malformed expression":        "config.org.example.scans.recognizeAutomatically ==",
		"an undeclared variable":        "target.isScan",
		"a variable of the target":      "target.isNote",
		"a variable of the window":      "window.isVaultOpen && config.org.example.scans.recognizeAutomatically == true",
		"an expression that is no bool": "config.org.example.scans.dpi",
	} {
		m := Manifest{ID: "a.b", Backend: Backend{Entrypoint: "bin/a"}, ActivationEvents: []ActivationEvent{{Event: "onFilesChanged:application/pdf", When: condition}}}
		issues := m.ActivationEvents.ListIssues()
		index := slices.IndexFunc(issues, func(issue error) bool { return errors.Is(issue, ErrInvalidActivationEvent) })
		if index < 0 {
			t.Errorf("%s: issues = %v, want ErrInvalidActivationEvent", name, issues)
			continue
		}
		if !hasWrappedCause(issues[index], ErrInvalidActivationEvent) {
			t.Errorf("%s: %v wraps no cause", name, issues[index])
		}
		if !strings.Contains(issues[index].Error(), "onFilesChanged:application/pdf") {
			t.Errorf("%s: %v does not name the event", name, issues[index])
		}
	}
}
