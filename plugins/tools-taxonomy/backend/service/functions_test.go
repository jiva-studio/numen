package service_test

import (
	"errors"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/searchfunction/searchfunctiontest"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/server"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/server/servertest"

	"github.com/jiva-studio/numen/plugins/tools-taxonomy/backend/internal/testsupport"
)

const functionToken = "tags-token"

type functionScene struct {
	vault  *testsupport.Garden
	client *searchfunctiontest.Client
}

func newFunctionScene(t *testing.T, values map[string]any) functionScene {
	t.Helper()
	p := newPlugin(t, values)
	handler, err := servertest.NewHandler(map[string]string{"NUMEN_PLUGIN_TOKEN": functionToken}, func(s *server.Server) error {
		p.app.Functions().Mount(s)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	httpServer := httptest.NewServer(handler)
	t.Cleanup(httpServer.Close)
	return functionScene{vault: p.vault, client: searchfunctiontest.NewClient(httpServer.Client(), httpServer.URL, functionToken)}
}

func getTagsVault() map[string]any {
	return map[string]any{
		"a.md": []any{"a"},
		"b.md": "A/b",
		"c.md": "#a",
		"d.md": "Ab",
		"e.md": nil,
		"f.md": []any{"Враджа/Матхура"},
	}
}

func callFunction(function, tag string) searchfunctiontest.Call {
	return searchfunctiontest.Call{Function: function, VaultID: "garden", IndexGeneration: "g4", Arguments: map[string]any{"tag": tag}}
}

func callTags(tag string) searchfunctiontest.Call {
	return callFunction("hasTag", tag)
}

func getPortVault() map[string]any {
	return map[string]any{
		"a.md": "Port",
		"b.md": "port",
		"c.md": "#Port",
		"d.md": []any{"Port/Cargo"},
		"e.md": "Portable",
		"f.md": nil,
	}
}

func getPortPaths() []string {
	return []string{"a.md", "b.md", "c.md", "d.md", "e.md", "f.md"}
}

func TestHasTagMatchesTheNotesWithTheTagOrANestedTagInAnyCase(t *testing.T) {
	s := newFunctionScene(t, getTagsVault())

	matched, warning, err := s.client.MatchDocuments(t.Context(), callTags("A"), []string{"a.md", "b.md", "c.md", "d.md", "e.md"})
	if err != nil {
		t.Fatal(err)
	}

	if !slices.Equal(matched, []string{"a.md", "b.md", "c.md"}) || warning != "" {
		t.Errorf("hasTag(\"A\") matched %v (%q), want a.md, b.md and c.md", matched, warning)
	}
	nested, _, err := s.client.MatchDocuments(t.Context(), callTags("враджа"), []string{"a.md", "f.md"})
	if err != nil || !slices.Equal(nested, []string{"f.md"}) {
		t.Errorf("hasTag(\"враджа\") matched %v, %v, want f.md", nested, err)
	}
}

func TestHasAnyTagFindsEveryNoteWithATagSortedWithTheExactCount(t *testing.T) {
	s := newFunctionScene(t, getTagsVault())

	found, err := s.client.FindDocuments(t.Context(), searchfunctiontest.Call{Function: "hasAnyTag", VaultID: "garden"}, 3)
	if err != nil {
		t.Fatal(err)
	}

	if !slices.Equal(found.Paths, []string{"a.md", "b.md", "c.md"}) || found.EstimatedCount != 5 {
		t.Errorf("hasAnyTag() found %v of %d, want the first three of five", found.Paths, found.EstimatedCount)
	}
}

func TestHasTagWithoutATagIsInvalidArgument(t *testing.T) {
	s := newFunctionScene(t, getTagsVault())

	_, err := s.client.FindDocuments(t.Context(), callTags(" # "), 10)

	if err == nil || !strings.Contains(err.Error(), "invalid_argument") || !strings.Contains(err.Error(), "hasTag needs a tag") {
		t.Errorf("err = %v, want InvalidArgument", err)
	}
}

func TestTagsThatCannotBeUpdatedAnswerWithAWarningOfTheGeneration(t *testing.T) {
	s := newFunctionScene(t, getTagsVault())
	if _, err := s.client.FindDocuments(t.Context(), callTags("a"), 10); err != nil {
		t.Fatal(err)
	}
	s.vault.Err = errors.New("the host is not answering")
	s.vault.SetTags("e.md", "a")

	found, err := s.client.FindDocuments(t.Context(), callTags("a"), 10)
	if err != nil {
		t.Fatal(err)
	}

	if !slices.Equal(found.Paths, []string{"a.md", "b.md", "c.md"}) || found.Warning != "the tags may be out of date (index generation g4)" {
		t.Errorf("found %v with %q, want the kept tags and a warning", found.Paths, found.Warning)
	}
}

func TestHasTagMatchesANestedTagInAnyCase(t *testing.T) {
	s := newFunctionScene(t, getPortVault())

	matched, _, err := s.client.MatchDocuments(t.Context(), callFunction("hasTag", "port"), getPortPaths())

	if err != nil || !slices.Equal(matched, []string{"a.md", "b.md", "c.md", "d.md"}) {
		t.Errorf("hasTag(\"port\") matched %v, %v, want a.md, b.md, c.md and d.md", matched, err)
	}
}

func TestHasTagExactlyMatchesTheNotesWithThatTagAloneInAnyCaseWithOrWithoutTheHash(t *testing.T) {
	s := newFunctionScene(t, getPortVault())

	matched, warning, err := s.client.MatchDocuments(t.Context(), callFunction("hasTagExactly", "Port"), getPortPaths())

	if err != nil || warning != "" || !slices.Equal(matched, []string{"a.md", "b.md", "c.md"}) {
		t.Errorf("hasTagExactly(\"Port\") matched %v (%q), %v, want a.md, b.md and c.md", matched, warning, err)
	}
	hashed, _, err := s.client.MatchDocuments(t.Context(), callFunction("hasTagExactly", " #PORT "), getPortPaths())
	if err != nil || !slices.Equal(hashed, []string{"a.md", "b.md", "c.md"}) {
		t.Errorf("hasTagExactly(\" #PORT \") matched %v, %v, want a.md, b.md and c.md", hashed, err)
	}
}

func TestHasTagExactlyDoesNotMatchTheNotesWithOnlyANestedTagOrALongerName(t *testing.T) {
	s := newFunctionScene(t, getPortVault())

	matched, _, err := s.client.MatchDocuments(t.Context(), callFunction("hasTagExactly", "Port"), []string{"d.md", "e.md"})

	if err != nil || len(matched) != 0 {
		t.Errorf("hasTagExactly(\"Port\") matched %v, %v, want no note", matched, err)
	}
	nested, _, err := s.client.MatchDocuments(t.Context(), callFunction("hasTagExactly", "port/cargo"), getPortPaths())
	if err != nil || !slices.Equal(nested, []string{"d.md"}) {
		t.Errorf("hasTagExactly(\"port/cargo\") matched %v, %v, want d.md", nested, err)
	}
}

func TestHasTagExactlyFindsTheNotesWithThatTagSortedWithTheExactCount(t *testing.T) {
	s := newFunctionScene(t, getPortVault())

	found, err := s.client.FindDocuments(t.Context(), callFunction("hasTagExactly", "Port"), 2)

	if err != nil || !slices.Equal(found.Paths, []string{"a.md", "b.md"}) || found.EstimatedCount != 3 {
		t.Errorf("hasTagExactly(\"Port\") found %v of %d, %v, want the first two of three", found.Paths, found.EstimatedCount, err)
	}
}

func TestHasTagAndHasTagExactlyMatchNoNoteWithoutTags(t *testing.T) {
	s := newFunctionScene(t, getPortVault())

	for _, function := range []string{"hasTag", "hasTagExactly"} {
		matched, _, err := s.client.MatchDocuments(t.Context(), callFunction(function, "Port"), []string{"f.md"})
		if err != nil || len(matched) != 0 {
			t.Errorf("%s(\"Port\") matched %v, %v, want no note", function, matched, err)
		}
	}
}

func TestHasTagExactlyWithoutATagIsInvalidArgument(t *testing.T) {
	s := newFunctionScene(t, getPortVault())

	_, err := s.client.FindDocuments(t.Context(), callFunction("hasTagExactly", " # "), 10)

	if err == nil || !strings.Contains(err.Error(), "invalid_argument") || !strings.Contains(err.Error(), "hasTagExactly needs a tag") {
		t.Errorf("err = %v, want InvalidArgument", err)
	}
}

func TestHasAnyTagMatchesTheNotesWithAnyTagAndNotThoseWithout(t *testing.T) {
	s := newFunctionScene(t, getPortVault())

	matched, _, err := s.client.MatchDocuments(t.Context(), searchfunctiontest.Call{Function: "hasAnyTag", VaultID: "garden"}, getPortPaths())

	if err != nil || !slices.Equal(matched, []string{"a.md", "b.md", "c.md", "d.md", "e.md"}) {
		t.Errorf("hasAnyTag() matched %v, %v, want every note but f.md", matched, err)
	}
}

func TestFunctionErrorsWhenCacheEmpty(t *testing.T) {
	s := newFunctionScene(t, getTagsVault())
	s.vault.Err = errors.New("the host is not answering")

	if _, _, err := s.client.MatchDocuments(t.Context(), callTags("a"), []string{"a.md"}); err == nil {
		t.Error("MatchDocuments = nil, want error when cache is empty and update fails")
	}
	if _, err := s.client.FindDocuments(t.Context(), callTags("a"), 10); err == nil {
		t.Error("FindDocuments = nil, want error when cache is empty and update fails")
	}
}
