package deadexports

import (
	"slices"
	"testing"
)

func TestGetContainerKey_NamesTheTypeOfAMethod(t *testing.T) {
	for key, want := range map[string]string{
		"go:mod/pkg|Type.Method":     "go:mod/pkg|Type",
		"go:mod/v1.2/pkg|Type.Write": "go:mod/v1.2/pkg|Type",
		"ts:pkg|Type.Method":         "ts:pkg|Type",
		"rpc:Service.Call":           "",
		"rpc:pkg|Service.Call":       "",
		"go:mod/pkg":                 "",
		"go:mod/pkg|Func":            "",
	} {
		if got := getContainerKey(key); got != want {
			t.Errorf("getContainerKey(%q) = %q, want %q", key, got, want)
		}
	}
}

func TestIsTestPath_ReadsTheSuffixAndTheDirectories(t *testing.T) {
	for rel, want := range map[string]bool{
		"libs/a/foo_test.go":          true,
		"libs/a/foo.test.ts":          true,
		"libs/a/foo.spec.ts":          true,
		"libs/a/foo.stories.ts":       true,
		"libs/a/foo.test.mjs":         true,
		"libs/a/foo.d.ts":             true,
		"libs/.hidden/foo.go":         true,
		"libs/servertest/foo.go":      true,
		"libs/testdata/foo.go":        true,
		"libs/testing/foo.go":         true,
		"libs/fixtures/foo.go":        true,
		"libs/e2e/foo.go":             true,
		"libs/node_modules/foo/a.mjs": true,
		"plugins/p/main.go":           false,
		"plugins/p/mytest.go":         false,
		"plugins/p/mytest":            false,
	} {
		if got := isTestPath(rel); got != want {
			t.Errorf("isTestPath(%q) = %v, want %v", rel, got, want)
		}
	}
}

func TestIsSupportKey_AcceptsOnlyAGoKeyOfATestPackageOfTheSDK(t *testing.T) {
	l := newFixtureLayout("/repo")
	for key, want := range map[string]bool{
		"go:fixture/sdk/servertest|New":   true,
		"ts:fixture/sdk/servertest|New":   false,
		"fixture/sdk/servertest|New":      false,
		"go:fixture/sdk/servertest":       false,
		"go:fixture/other/servertest|New": false,
		"go:fixture/sdk/server|New":       false,
	} {
		if got := l.isSupportKey(key); got != want {
			t.Errorf("isSupportKey(%q) = %v, want %v", key, got, want)
		}
	}
}

func TestClassify_NamesTheConsumerOfAFile(t *testing.T) {
	l := newFixtureLayout("/repo")
	l.protocolDir = "libs/protocol"
	for _, one := range []struct {
		rel      string
		kind     place
		consumer string
	}{
		{"", placeNone, ""},
		{"libs/protocol/connect/client.go", placeNone, ""},
		{"sdk", placeLibrary, ""},
		{"sdk/server/a.go", placeLibrary, ""},
		{"sdk-ts/src/index.ts", placeLibrary, ""},
		{"sdk/servertest/a.go", placeSupport, ""},
		{"sdk/servertest/a_test.go", placeNone, ""},
		{"sdk/servertest/README.md", placeNone, ""},
		{"libs/servertest/a.go", placeNone, ""},
		{"plugins/p/a_test.go", placeNone, ""},
		{"plugins/p", placeNone, ""},
		{"plugins/p/main.go", placeConsumer, "plugin p"},
		{"apps/desktop/main.go", placeConsumer, "app desktop"},
		{"libs/core/pkg/file.go", placeConsumer, "package libs/core/pkg"},
		{"tools/a/b.go", placeNone, ""},
	} {
		kind, consumer := l.classify(one.rel)
		if kind != one.kind || consumer != one.consumer {
			t.Errorf("classify(%q) = (%v, %q), want (%v, %q)", one.rel, kind, consumer, one.kind, one.consumer)
		}
	}
}

func TestConsumerGraph_IgnoresAnEdgeWithoutTwoKeys(t *testing.T) {
	g := consumerGraph{consumers: map[string]map[string]bool{}, users: map[string]map[string]bool{}}
	for _, edge := range [][2]string{{"", "user"}, {"target", ""}, {"same", "same"}} {
		g.addEdge(edge[0], edge[1])
	}
	if len(g.users) != 0 {
		t.Errorf("users = %v, want none", g.users)
	}
}

func newItem(name, file string) item {
	return item{Key: "go:fixture/sdk/a|" + name, Name: name, Position: file + ":1"}
}

func TestFindDeadExports_FollowsTheUsesToAConsumer(t *testing.T) {
	const plugin, library, test = "plugins/p/main.go", "sdk/a/a.go", "plugins/p/main_test.go"
	newKey := func(name string) string { return "go:fixture/sdk/a|" + name }
	for _, one := range []struct {
		name string
		part usage
		want []string
	}{
		{
			name: "a type whose method a plugin uses",
			part: usage{
				items: []item{newItem("Shelf", library)},
				uses:  []use{{target: newKey("Shelf.Sort"), file: plugin, user: "go:fixture/plugins/p|Main"}},
			},
		},
		{
			name: "a type whose method answers an interface that a plugin uses",
			part: usage{
				items: []item{newItem("Shelf", library)},
				uses:  []use{{target: newKey("Sorter.Sort"), file: plugin, user: "go:fixture/plugins/p|Main"}},
				edges: [][2]string{{newKey("Shelf.Sort"), newKey("Sorter.Sort")}},
			},
		},
		{
			name: "a type whose method only a test reaches through an edge",
			part: usage{
				items:    []item{newItem("Frame", library)},
				testUses: []use{{target: newKey("Frame.Read"), file: test}},
				edges:    [][2]string{{newKey("Open"), newKey("Frame.Read")}},
			},
		},
		{
			name: "a type whose library method a test uses",
			part: usage{
				items:    []item{newItem("Shelf", library)},
				uses:     []use{{target: newKey("Label"), file: library, user: newKey("Shelf.Sort")}},
				testUses: []use{{target: newKey("Shelf.Sort"), file: test}},
			},
		},
		{
			name: "a function that a plugin reaches through two library functions",
			part: usage{
				items: []item{newItem("Label", library)},
				uses: []use{
					{target: newKey("Label"), file: library, user: newKey("Shelf.Name")},
					{target: newKey("Shelf.Name"), file: library, user: newKey("List")},
					{target: newKey("List"), file: plugin, user: "go:fixture/plugins/p|Main"},
				},
			},
		},
		{
			name: "a function listed twice",
			part: usage{items: []item{newItem("Orphan", library), newItem("Orphan", library)}},
			want: []string{"Orphan"},
		},
		{
			name: "a generated file outside the contracts",
			part: usage{items: []item{newItem("Message", "sdk/a/a.pb.go")}},
			want: []string{"Message"},
		},
		{
			name: "an RPC in a generated file of a contract",
			part: usage{items: []item{{Key: "rpc:ShelfService.Sort", Name: "ShelfService.Sort", Position: "sdk/contracts/shelf.pb.go:1"}}},
			want: []string{"ShelfService.Sort"},
		},
	} {
		t.Run(one.name, func(t *testing.T) {
			var got []string
			for _, dead := range findDeadExports([]usage{one.part}, newFixtureLayout("/repo")) {
				got = append(got, dead.name)
			}
			if !slices.Equal(got, one.want) {
				t.Errorf("findDeadExports = %q, want %q", got, one.want)
			}
		})
	}
}
