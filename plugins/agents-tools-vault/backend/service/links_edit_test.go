package service_test

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/hosttest"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/markdown"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/tools"
)

type linkAddItem struct {
	From    string `json:"from"`
	Address string `json:"address"`
	Error   string `json:"error"`
}

type linkAddOutput struct {
	Results []linkAddItem `json:"results"`
}

type linkEditOutput struct {
	Path string `json:"path"`
}

func readLinks(t *testing.T, v *hosttest.Vault, notePath string) []domain.Link {
	t.Helper()
	content, ok := v.ReadContent(notePath)
	if !ok {
		t.Fatalf("%s is not in the vault", notePath)
	}
	return markdown.Parse(domain.FileStat{Path: notePath}, []byte(content)).Links
}

func findLink(links []domain.Link, to string, role domain.LinkRole) (domain.Link, bool) {
	for _, l := range links {
		if l.Target.Value == to && l.Role == role {
			return l, true
		}
	}
	return domain.Link{}, false
}

func newLinkedGeologyVault(t *testing.T) (*hosttest.Vault, *tools.Registry) {
	t.Helper()
	v, registry := newGeologyVault(t)
	v.WriteFile("Rocks/Basalt.md", "---\ntitle: Basalt\nlinks:\n"+
		"  - to: Granite\n    role: jump\n    label: cousin\n    note: both are igneous\n"+
		"  - to: Granite\n    role: ref\n"+
		"  - to: Minerals\n    role: parent\n"+
		"---\nA volcanic rock.\n")
	if links := readLinks(t, v, "Rocks/Basalt.md"); len(links) != 3 {
		t.Fatalf("the fixture has %d links, want 3: %+v", len(links), links)
	}
	return v, registry
}

func TestLinkAddWritesTheLinksIntoTheFrontmatterOfEachNote(t *testing.T) {
	v, registry := newGeologyVault(t)

	arguments := `{"links":[
		{"from":"Rocks/Basalt.md","address":"Granite","role":"jump","label":"cousin","note":"both are igneous"},
		{"from":"Rocks/Basalt.md","address":"Minerals","role":"parent","type":"source"},
		{"from":"Minerals.md","address":"Granite","role":"child"}]}`
	var out linkAddOutput
	decodeInto(t, callTool(t, registry, geologyVault, "link_add", arguments), &out)
	if len(out.Results) != 3 {
		t.Fatalf("got %d results, want 3: %+v", len(out.Results), out.Results)
	}
	for i, want := range []struct{ from, to string }{
		{"Rocks/Basalt.md", "Granite"}, {"Rocks/Basalt.md", "Minerals"}, {"Minerals.md", "Granite"},
	} {
		if got := out.Results[i]; got.From != want.from || got.Address != want.to || got.Error != "" {
			t.Errorf("result %d = %+v, want %s to %s with no error", i, got, want.from, want.to)
		}
	}

	content, _ := v.ReadContent("Rocks/Basalt.md")
	if !strings.Contains(content, "links:") || !strings.HasSuffix(content, "A volcanic rock.\n") {
		t.Errorf("Rocks/Basalt.md contains %q, want a links block and the body kept", content)
	}
	links := readLinks(t, v, "Rocks/Basalt.md")
	jump, ok := findLink(links, "Granite", domain.RoleJump)
	if !ok || jump.Label != "cousin" || jump.Note != "both are igneous" {
		t.Errorf("links of Rocks/Basalt.md = %+v, want a jump to Granite labeled cousin with its note", links)
	}
	if parent, ok := findLink(links, "Minerals", domain.RoleParent); !ok || parent.Type != "source" {
		t.Errorf("links of Rocks/Basalt.md = %+v, want a parent link to Minerals of type source", links)
	}
	if _, ok := findLink(readLinks(t, v, "Minerals.md"), "Granite", domain.RoleChild); !ok {
		t.Errorf("links of Minerals.md = %+v, want a child link to Granite", readLinks(t, v, "Minerals.md"))
	}
}

func TestLinkAddWritesIntoTheNoteAsItIsNow(t *testing.T) {
	v, registry := newGeologyVault(t)
	v.WriteFile("Rocks/Basalt.md", "---\ntitle: Basalt\n---\nA volcanic rock, changed by another program.\n")

	var out linkAddOutput
	decodeInto(t, callTool(t, registry, geologyVault, "link_add",
		`{"links":[{"from":"Rocks/Basalt.md","address":"Granite","role":"jump"}]}`), &out)
	if len(out.Results) != 1 || out.Results[0].Error != "" {
		t.Fatalf("results = %+v, want the link written", out.Results)
	}
	content, _ := v.ReadContent("Rocks/Basalt.md")
	if !strings.HasSuffix(content, "A volcanic rock, changed by another program.\n") {
		t.Errorf("Rocks/Basalt.md contains %q, want the change of the other program kept", content)
	}
	if _, ok := findLink(readLinks(t, v, "Rocks/Basalt.md"), "Granite", domain.RoleJump); !ok {
		t.Errorf("links of Rocks/Basalt.md = %+v, want a jump to Granite", readLinks(t, v, "Rocks/Basalt.md"))
	}
}

func TestLinkAddReportsAnUnknownRoleOrNoTargetPerLink(t *testing.T) {
	v, registry := newGeologyVault(t)
	mineralsBefore, _ := v.ReadContent("Minerals.md")
	graniteBefore, _ := v.ReadContent("Rocks/Granite.md")

	arguments := `{"links":[
		{"from":"Minerals.md","address":"Granite","role":"sideways"},
		{"from":"Rocks/Basalt.md","address":"Granite","role":"jump"},
		{"from":"Rocks/Granite.md","address":"","role":"jump"}]}`
	var out linkAddOutput
	decodeInto(t, callTool(t, registry, geologyVault, "link_add", arguments), &out)
	if len(out.Results) != 3 {
		t.Fatalf("got %d results, want 3: %+v", len(out.Results), out.Results)
	}
	if out.Results[0].Error == "" {
		t.Errorf("result of the unknown role = %+v, want an error", out.Results[0])
	}
	if out.Results[1].Error != "" {
		t.Errorf("result of Rocks/Basalt.md = %+v, want it written", out.Results[1])
	}
	if want := "a link needs somewhere to go"; !strings.Contains(out.Results[2].Error, want) {
		t.Errorf("result of the empty target = %+v, want the host's error %q", out.Results[2], want)
	}
	requireContent(t, v, "Minerals.md", mineralsBefore)
	requireContent(t, v, "Rocks/Granite.md", graniteBefore)
	if _, ok := findLink(readLinks(t, v, "Rocks/Basalt.md"), "Granite", domain.RoleJump); !ok {
		t.Errorf("links of Rocks/Basalt.md = %+v, want a jump to Granite", readLinks(t, v, "Rocks/Basalt.md"))
	}
}

func TestLinkAddOfFiftyOneLinksSendsThemToTheHost(t *testing.T) {
	_, calls, registry := newLinkHostVault(t)
	links := make([]map[string]string, 51)
	for i := range links {
		links[i] = map[string]string{"from": "Rocks/Basalt.md", "address": fmt.Sprintf("Pebble %d", i), "role": "jump"}
	}
	raw, err := json.Marshal(map[string]any{"links": links})
	if err != nil {
		t.Fatal(err)
	}

	var out linkAddOutput
	decodeInto(t, callTool(t, registry, geologyVault, "link_add", string(raw)), &out)
	if len(calls.additions) != 1 || len(calls.additions[0]) != 51 {
		t.Errorf("the host received the additions of %d calls, want one call of 51 links", len(calls.additions))
	}
	if len(out.Results) != 51 {
		t.Errorf("got %d results, want 51", len(out.Results))
	}
}

func TestLinkToolsNameTheTargetAddressAndTakeNoFingerprint(t *testing.T) {
	_, registry := newLinkedGeologyVault(t)

	answer := decodeAnswer(t, callTool(t, registry, geologyVault, "link_add",
		`{"links":[{"from":"Rocks/Basalt.md","address":"Fossils","role":"jump"}]}`))
	results := requireList(t, "answer[results]", answer["results"])
	if len(results) != 1 {
		t.Fatalf("results = %v, want one", results)
	}
	result, isObject := results[0].(map[string]any)
	if !isObject {
		t.Fatalf("the result is %v, not an object", results[0])
	}
	requireKeys(t, "a result of link_add", result, []string{"from", "address"}, []string{"to", "fingerprint"})
	if result["address"] != "Fossils" {
		t.Errorf("the result of link_add has the address %v, want Fossils", result["address"])
	}

	requireKeys(t, "the input schema of a link of link_add", getSchemaProperties(t, getToolSchema(t, registry, "link_add", false), "links"),
		[]string{"address"}, []string{"to", "fingerprint"})
	requireKeys(t, "the output schema of a result of link_add", getSchemaProperties(t, getToolSchema(t, registry, "link_add", true), "results"),
		[]string{"address"}, []string{"to", "fingerprint"})
	for _, name := range []string{"link_update", "link_remove"} {
		requireKeys(t, "the input schema of "+name, getSchemaProperties(t, getToolSchema(t, registry, name, false)),
			[]string{"address"}, []string{"to", "fingerprint"})
		requireKeys(t, "the output schema of "+name, getSchemaProperties(t, getToolSchema(t, registry, name, true)),
			[]string{"path"}, []string{"fingerprint"})
	}
}

func TestLinkToolsRejectTheToArgument(t *testing.T) {
	v, registry := newLinkedGeologyVault(t)
	before, _ := v.ReadContent("Rocks/Basalt.md")

	for name, arguments := range map[string]string{
		"link_add":    `{"links":[{"from":"Rocks/Basalt.md","to":"Fossils","role":"jump"}]}`,
		"link_update": `{"from":"Rocks/Basalt.md","to":"Minerals","label":"made of"}`,
		"link_remove": `{"from":"Rocks/Basalt.md","to":"Granite"}`,
	} {
		text := getRejectionText(t, registry, geologyVault, name, arguments)
		if !strings.Contains(text, "to is not known") && !strings.Contains(text, "address is missing") {
			t.Errorf("%s with the argument to gave the error %q, want to rejected as not known or address as missing", name, text)
		}
	}
	requireContent(t, v, "Rocks/Basalt.md", before)
}

func TestLinkEditWithAnEmptyAddressIsRejected(t *testing.T) {
	_, registry := newLinkedGeologyVault(t)

	for name, arguments := range map[string]string{
		"link_update": `{"from":"Rocks/Basalt.md","address":"","label":"made of"}`,
		"link_remove": `{"from":"Rocks/Basalt.md","address":""}`,
	} {
		text := getRejectionText(t, registry, geologyVault, name, arguments)
		if want := name + ": address is required"; text != want {
			t.Errorf("%s with an empty address gave the error %q, want %q", name, text, want)
		}
	}
}

func TestLinkUpdateChangesTheLabelAndKeepsTheRoleLeftOut(t *testing.T) {
	v, registry := newLinkedGeologyVault(t)

	var out linkEditOutput
	decodeInto(t, callTool(t, registry, geologyVault, "link_update",
		`{"from":"Rocks/Basalt.md","address":"Minerals","label":"made of"}`), &out)
	if out.Path != "Rocks/Basalt.md" {
		t.Errorf("result = %+v, want Rocks/Basalt.md", out)
	}
	links := readLinks(t, v, "Rocks/Basalt.md")
	if parent, ok := findLink(links, "Minerals", domain.RoleParent); !ok || parent.Label != "made of" {
		t.Errorf("links = %+v, want the parent link to Minerals labeled made of", links)
	}
	if len(links) != 3 {
		t.Errorf("got %d links, want 3: %+v", len(links), links)
	}
}

func TestLinkUpdateKeepsTheFieldsLeftOut(t *testing.T) {
	v, registry := newGeologyVault(t)
	v.WriteFile("Rocks/Basalt.md", "---\ntitle: Basalt\nlinks:\n"+
		"  - to: Granite\n    role: jump\n    type: contrast\n    label: cousin\n    note: both are igneous\n"+
		"---\nA volcanic rock.\n")

	callTool(t, registry, geologyVault, "link_update", `{"from":"Rocks/Basalt.md","address":"Granite","role":"ref"}`)
	links := readLinks(t, v, "Rocks/Basalt.md")
	if len(links) != 1 {
		t.Fatalf("got %d links, want 1: %+v", len(links), links)
	}
	got := links[0]
	if got.Target.Value != "Granite" || got.Role != domain.RoleRef {
		t.Errorf("link = %+v, want a ref to Granite", got)
	}
	if got.Type != "contrast" || got.Label != "cousin" || got.Note != "both are igneous" {
		t.Errorf("link = %+v, want type contrast, label cousin and note both are igneous kept", got)
	}
}

func TestLinkUpdateWritesIntoTheNoteAsItIsNow(t *testing.T) {
	v, registry := newLinkedGeologyVault(t)
	content, _ := v.ReadContent("Rocks/Basalt.md")
	v.WriteFile("Rocks/Basalt.md", content+otherProgramLine)

	callTool(t, registry, geologyVault, "link_update", `{"from":"Rocks/Basalt.md","address":"Minerals","label":"made of"}`)
	after, _ := v.ReadContent("Rocks/Basalt.md")
	if !strings.HasSuffix(after, otherProgramLine) {
		t.Errorf("Rocks/Basalt.md contains %q, want the change of the other program kept", after)
	}
	if parent, ok := findLink(readLinks(t, v, "Rocks/Basalt.md"), "Minerals", domain.RoleParent); !ok || parent.Label != "made of" {
		t.Errorf("links = %+v, want the parent link to Minerals labeled made of", readLinks(t, v, "Rocks/Basalt.md"))
	}
}

func TestLinkUpdateWithAMissingLinkOrUnknownRoleIsRejected(t *testing.T) {
	v, registry := newLinkedGeologyVault(t)
	before, _ := v.ReadContent("Rocks/Basalt.md")

	for _, arguments := range []string{
		`{"from":"Rocks/Basalt.md","address":"Fossils","label":"none"}`,
		`{"from":"Rocks/Basalt.md","address":"Minerals","role":"sideways"}`,
	} {
		requireRejection(t, registry, geologyVault, "link_update", arguments)
	}
	requireContent(t, v, "Rocks/Basalt.md", before)
}

func TestLinkRemoveRemovesEveryLinkToTheTarget(t *testing.T) {
	v, registry := newLinkedGeologyVault(t)

	var out linkEditOutput
	decodeInto(t, callTool(t, registry, geologyVault, "link_remove", `{"from":"Rocks/Basalt.md","address":"Granite"}`), &out)
	if out.Path != "Rocks/Basalt.md" {
		t.Errorf("result = %+v, want Rocks/Basalt.md", out)
	}
	links := readLinks(t, v, "Rocks/Basalt.md")
	if len(links) != 1 || links[0].Target.Value != "Minerals" {
		t.Errorf("links = %+v, want only the parent link to Minerals", links)
	}
}

func TestLinkRemoveWithARoleRemovesOnlyTheLinkOfThatRole(t *testing.T) {
	v, registry := newLinkedGeologyVault(t)

	callTool(t, registry, geologyVault, "link_remove", `{"from":"Rocks/Basalt.md","address":"Granite","role":"ref"}`)
	links := readLinks(t, v, "Rocks/Basalt.md")
	if _, ok := findLink(links, "Granite", domain.RoleRef); ok {
		t.Errorf("links = %+v, want the ref to Granite removed", links)
	}
	if _, ok := findLink(links, "Granite", domain.RoleJump); !ok {
		t.Errorf("links = %+v, want the jump to Granite kept", links)
	}
	if len(links) != 2 {
		t.Errorf("got %d links, want 2: %+v", len(links), links)
	}
}

func TestLinkRemoveWithoutAMatchingLinkIsRejected(t *testing.T) {
	v, registry := newLinkedGeologyVault(t)
	before, _ := v.ReadContent("Rocks/Basalt.md")

	for _, arguments := range []string{
		`{"from":"Rocks/Basalt.md","address":"Fossils"}`,
		`{"from":"Rocks/Basalt.md","address":"Granite","role":"child"}`,
	} {
		requireRejection(t, registry, geologyVault, "link_remove", arguments)
	}
	requireContent(t, v, "Rocks/Basalt.md", before)
}
