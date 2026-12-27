package service_test

import (
	"reflect"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/tools"

	"github.com/jiva-studio/numen/plugins/tools-taxonomy/backend/internal/testsupport"
)

func (p plugin) callTool(t *testing.T, vault, name, arguments string) (answer []byte, failure string) {
	t.Helper()
	res, err := p.app.Tools().InvokeTool(t.Context(), tools.Call{Name: name, Arguments: []byte(arguments), VaultID: vault})
	if err != nil {
		t.Fatal(err)
	}
	if res.GetResult().GetIsError() {
		return nil, res.GetResult().GetText()
	}
	return res.GetResult().GetStructured(), ""
}

func newWrite(path string, before, after any) host.FrontmatterWrite {
	return host.FrontmatterWrite{
		Path: path, Values: map[string]any{"tags": after}, Baseline: domain.FileStat{Path: path, Hash: testsupport.GetHash(before)},
	}
}

func TestEachWritingToolWritesTheTagsAndReturnsItsAnswer(t *testing.T) {
	for name, c := range map[string]struct {
		tool, arguments, answer string
		write                   host.FrontmatterWrite
	}{
		"tags are added to the notes": {
			"tag_add", `{"notes":[{"path":"Quay.md","tags":["Harbor","Ships"]},{"path":"Missing.md","tags":["Ships"]}]}`,
			`{"results":[{"path":"Quay.md","tags":["Port","Harbor","Ships"],"fingerprint":"HASH"},` +
				`{"path":"Missing.md","error":"Missing.md does not exist: ` + host.ErrNotExist.Error() + `"}]}`,
			newWrite("Quay.md", []any{"Port"}, []string{"Port", "Harbor", "Ships"}),
		},
		"the last tag is removed": {
			"tag_remove", `{"path":"Quay.md","tags":["port"]}`, `{"path":"Quay.md","tags":[],"fingerprint":"HASH"}`,
			newWrite("Quay.md", []any{"Port"}, nil),
		},
		"one of the tags is removed": {
			"tag_remove", `{"path":"Pier.md","tags":["Ships"]}`, `{"path":"Pier.md","tags":["Harbor"],"fingerprint":"HASH"}`,
			newWrite("Pier.md", []any{"Harbor", "Ships"}, []string{"Harbor"}),
		},
		"a tag is renamed": {
			"tag_rename", `{"from":"port","to":"Sea"}`, `{"changedCount":1,"isMerged":true,"failures":[]}`,
			newWrite("Quay.md", []any{"Port"}, []string{"Sea"}),
		},
	} {
		t.Run(name, func(t *testing.T) {
			p := newPlugin(t, map[string]any{"Quay.md": []any{"Port"}, "Dock.md": "Sea", "Pier.md": []any{"Harbor", "Ships"}})

			answer, failure := p.callTool(t, "garden", c.tool, c.arguments)

			want := strings.ReplaceAll(c.answer, "HASH", testsupport.GetHash(c.write.Values["tags"]))
			if failure != "" || !isSameJSON(t, answer, []byte(want)) {
				t.Errorf("%s gave %s and the error %q, want %s", c.tool, answer, failure, want)
			}
			if !reflect.DeepEqual(p.vault.Writes, []host.FrontmatterWrite{c.write}) {
				t.Errorf("the host got %+v, want %+v", p.vault.Writes, c.write)
			}
		})
	}
}

func TestTagRenameListsTheNotesWithTheirWriteErrors(t *testing.T) {
	p := newPlugin(t, map[string]any{"Quay.md": "Port"})
	p.vault.Refused["Quay.md"] = host.ErrPermissionDenied

	answer, failure := p.callTool(t, "garden", "tag_rename", `{"from":"Port","to":"Sea"}`)

	want := `{"changedCount":0,"isMerged":false,"failures":[{"path":"Quay.md","error":"` + host.ErrPermissionDenied.Error() + `"}]}`
	if failure != "" || !isSameJSON(t, answer, []byte(want)) {
		t.Errorf("tag_rename gave %s and the error %q, want %s", answer, failure, want)
	}
}

func TestAWritingToolReturnsTheErrorOfTheCallAndRequiresAVault(t *testing.T) {
	p := newPlugin(t, map[string]any{"Quay.md": "Port"})
	for _, c := range []struct{ tool, arguments, want string }{
		{"tag_add", `{"notes":[]}`, "notes is required"},
		{"tag_remove", `{"path":"Quay.md","tags":["Sea"]}`, "Quay.md has no tag Sea"},
		{"tag_rename", `{"from":"Sea","to":"Port"}`, "no note has the tag Sea"},
	} {
		if _, failure := p.callTool(t, "garden", c.tool, c.arguments); !strings.Contains(failure, c.want) {
			t.Errorf("%s gave the error %q, want %q in it", c.tool, failure, c.want)
		}
		if _, failure := p.callTool(t, "", c.tool, c.arguments); !strings.Contains(failure, "the call names no vault") {
			t.Errorf("%s without a vault gave the error %q", c.tool, failure)
		}
	}
	if len(p.vault.Writes) != 0 {
		t.Errorf("the host got %+v, want no write", p.vault.Writes)
	}
}
