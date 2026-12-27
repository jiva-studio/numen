package editor_test

import (
	"fmt"
	"slices"
	"sort"
	"strings"
	"testing"

	"connectrpc.com/connect"

	"github.com/jiva-studio/numen/libs/shared/note/domain"
	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
)

func noteWith(title string, links ...string) string {
	body := "---\ntitle: " + title + "\n"
	if len(links) > 0 {
		body += "links:\n"
		for _, l := range links {
			role, to, _ := strings.Cut(l, " ")
			body += fmt.Sprintf("  - to: %s\n    role: %s\n", to, role)
		}
	}
	return body + "---\n\n# " + title + "\n"
}

func relatedVault() map[string]string {
	return map[string]string{
		"Entropy.md": noteWith("Entropy", "parent Physics", "child Heat", "child Work", "jump Order"),
		"Heat.md":    noteWith("Heat", "child Engine", "parent Entropy"),
		"Work.md":    noteWith("Work", "child Engine"),
		"Engine.md":  noteWith("Engine"),
		"Order.md":   noteWith("Order"),
		"Physics.md": noteWith("Physics", "parent Science", "child Optics", "child Mirror", "jump Cosmos"),
		"Science.md": noteWith("Science"),
		"Cosmos.md":  noteWith("Cosmos"),
		"Optics.md":  noteWith("Optics", "child Lens"),
		"Mirror.md":  noteWith("Mirror"),
		"Lens.md":    noteWith("Lens"),
	}
}

func askRelated(t *testing.T, client questions, path string, depth uint32) (*v1.NoteGraph, error) {
	t.Helper()
	got, err := client.ListRelatedNotes(t.Context(), connect.NewRequest(&v1.ListRelatedNotesRequest{Paths: []string{path}, Depth: depth}))
	if err != nil {
		return nil, err
	}
	return graphOf(t, got.Msg), nil
}

func graphOf(t *testing.T, msg *v1.ListRelatedNotesResponse) *v1.NoteGraph {
	t.Helper()
	if len(msg.GetGraphs()) != 1 {
		t.Fatalf("%d graphs for one path, want 1", len(msg.GetGraphs()))
	}
	return msg.GetGraphs()[0]
}

func mustAskRelated(t *testing.T, client questions, path string, depth uint32) *v1.NoteGraph {
	t.Helper()
	got, err := askRelated(t, client, path, depth)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func itemsRelatedTo(msg *v1.NoteGraph, relatedTo string) []string {
	var out []string
	for _, r := range msg.GetRelatedNotes() {
		if r.GetRelatedTo() == relatedTo {
			out = append(out, r.GetRelation().String()+" "+r.GetNote().GetPath())
		}
	}
	sort.Strings(out)
	return out
}

func TestDepthTwoAnswersTheNotesRelatedToEachRelatedNote(t *testing.T) {
	t.Parallel()
	client, _ := openVault(t, relatedVault())

	got := mustAskRelated(t, client, "Entropy.md", 2)

	if want := []string{"RELATION_CHILD Engine.md"}; !slices.Equal(itemsRelatedTo(got, "Heat.md"), want) {
		t.Errorf("related to Heat: %v, want %v", itemsRelatedTo(got, "Heat.md"), want)
	}
	want := []string{"RELATION_CHILD Mirror.md", "RELATION_CHILD Optics.md", "RELATION_JUMP Cosmos.md", "RELATION_PARENT Science.md"}
	if g := itemsRelatedTo(got, "Physics.md"); !slices.Equal(g, want) {
		t.Errorf("related to Physics: %v, want %v", g, want)
	}
	if n := len(itemsRelatedTo(got, "")); n != 6 {
		t.Errorf("%d notes related to the focus, want the 6 of depth 1 only", n)
	}
}

func TestAnItemOfDepthTwoCarriesTheTypeAndTabKindItHasAsAFocus(t *testing.T) {
	t.Parallel()
	client, _ := openVault(t, map[string]string{
		"Entropy.md": noteWith("Entropy", "child Heat"),
		"Heat.md":    noteWith("Heat", "child Gauge"),
		"Gauge.md":   "---\ntype: sample\ntitle: Gauge\n---\n\n# Gauge\n",
	})

	two := mustAskRelated(t, client, "Entropy.md", 2)
	asFocus := mustAskRelated(t, client, "Gauge.md", 1)

	var item *v1.RelatedNote
	for _, r := range two.GetRelatedNotes() {
		if r.GetNote().GetPath() == "Gauge.md" && r.GetRelatedTo() == "Heat.md" {
			item = r
		}
	}
	if item == nil {
		t.Fatal("Gauge is not an item of Heat")
	}
	if item.GetType() != "sample" || item.GetType() != asFocus.GetFocusType() || item.GetTabKind() != asFocus.GetFocusTabKind() {
		t.Errorf("type %q and tab kind %q, want %q and %q", item.GetType(), item.GetTabKind(), asFocus.GetFocusType(), asFocus.GetFocusTabKind())
	}
}

func TestADepthBeyondTwoIsAnError(t *testing.T) {
	t.Parallel()
	client, _ := openVault(t, relatedVault())

	_, err := askRelated(t, client, "Entropy.md", 3)

	if connect.CodeOf(err) != connect.CodeInvalidArgument {
		t.Errorf("depth 3: %v, want invalid argument", err)
	}
	for _, depth := range []uint32{0, 1} {
		if n := len(mustAskRelated(t, client, "Entropy.md", depth).GetRelatedNotes()); n != 6 {
			t.Errorf("depth %d: %d related notes, want the 6 of depth 1", depth, n)
		}
	}
}

func askManyRelated(t *testing.T, client questions, paths []string, depth uint32) (*v1.ListRelatedNotesResponse, error) {
	t.Helper()
	got, err := client.ListRelatedNotes(t.Context(), connect.NewRequest(&v1.ListRelatedNotesRequest{Paths: paths, Depth: depth}))
	if err != nil {
		return nil, err
	}
	return got.Msg, nil
}

func TestMoreThanTheMostPathsFailTheCall(t *testing.T) {
	t.Parallel()
	client, _ := openVault(t, relatedVault())
	paths := func(n int) []string {
		out := make([]string, n)
		for i := range out {
			out[i] = "Heat.md"
		}
		return out
	}

	got, err := askManyRelated(t, client, paths(domain.MaxRelatedNotePaths), 1)
	if err != nil || len(got.GetGraphs()) != domain.MaxRelatedNotePaths {
		t.Errorf("the most paths: %d graphs (%v), want %d", len(got.GetGraphs()), err, domain.MaxRelatedNotePaths)
	}
	_, err = askManyRelated(t, client, paths(domain.MaxRelatedNotePaths+1), 1)
	if connect.CodeOf(err) != connect.CodeInvalidArgument {
		t.Errorf("one path more than the most: %v, want invalid argument", err)
	}
}
