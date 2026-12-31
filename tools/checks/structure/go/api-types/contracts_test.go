package apitypes

import (
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/tools/checks/structure/go/load"
)

func TestSharedContractChecksTheActualServiceAndBothMessageShapes(t *testing.T) {
	files := listPlantedFiles()
	files["libs/plugin/sdk-go/server/server.go"] += `
type Server struct{}
func (*Server) NewAPI(service string) *API { return &API{} }
`
	files["plugins/attic/manifest.json"] = `{"services":["example.attic","example.other"]}`
	files["plugins/attic/testdata/contracts.json"] = `{"example.attic":"archive"}`
	files["plugins/shelf/testdata/contracts.json"] = "{}"
	files["plugins/attic/backend/service/mount.go"] = writeGoSource(`package service

import (
	"context"
	"fixture/libs/plugin/sdk-go/server"
)

type Request struct { VaultID string 'json:"vaultId"' }
type Response struct { Revision uint64 'json:"sourceRevision"' }
func read(context.Context, Request) (Response, error) { return Response{}, nil }

func Mount(s *server.Server) {
	api := s.NewAPI("example.attic")
	server.Handle(api, "Read", read)
	server.Handle(api, "Write", read)
	api = s.NewAPI("example.other")
	server.Handle(api, "Other", read)
}
`)
	files["libs/plugin/sdk-ts/package.json"] = `{"name":"@numen/plugin-sdk"}`
	files["libs/plugin/sdk-ts/tsconfig.json"] = files["apps/phone/ui/tsconfig.json"]
	files["libs/plugin/sdk-ts/src/contracts/archive/client.ts"] = `
interface ContractApi {
  call<Req, Res>(method: string, request: Req): Promise<Res>
}
export const read = (api: ContractApi) =>
  api.call<{ vaultId: number }, { sourceRevision: string }>('Read', { vaultId: 1 })
export const other = (api: ContractApi) =>
  api.call<{ vaultId: string }, { sourceRevision: number }>('Other', { vaultId: 'writing' })
`
	dir := load.WriteTreeFixture(t, files)
	l := layout{root: getRealDir(t, dir), modulePath: "fixture/", serverPath: "fixture/libs/plugin/sdk-go/server", phoneDir: "apps/phone/ui"}
	findings, _ := runAPITypes(t, load.LoadFixture(t, dir), l)
	var got []string
	for _, item := range findings {
		if strings.Contains(item.place, "src/contracts/archive/") || strings.HasSuffix(item.place, "testdata/contracts.json") {
			got = append(got, item.text)
		}
	}
	slices.Sort(got)
	want := []string{
		"Read request.vaultId: Go has a string, TypeScript has a number",
		"Read response.sourceRevision: Go has a number, TypeScript has a string",
		"expected a nonempty service-to-contract map",
		"the SDK contract does not call Write",
		"the frontend calls Other, which the backend does not serve",
	}
	if !slices.Equal(got, want) {
		t.Fatalf("shared contract findings: %q, want %q", got, want)
	}
}

func TestSharedContractRequiresTypedCallsForEveryMethod(t *testing.T) {
	bindings := []contractBinding{{plugin: "attic", service: "example.attic", contract: "archive"}}
	served := map[string][]servedMethod{"attic": {{service: "example.attic", name: "Read"}}}
	frontends := map[string]frontend{contractSDK: {Calls: []tsCall{{Place: "src/contracts/other/client.ts:1", Method: "Read"}}}}
	got := addContractCalls(served, frontends, bindings)
	if len(got) != 2 || len(frontends["attic"].Calls) != 0 {
		t.Fatalf("unrelated contract: %v, %+v", got, frontends["attic"])
	}
}

func TestContractService_ResolvesOnlyTheSDKConstructor(t *testing.T) {
	dir := load.WriteTreeFixture(t, map[string]string{
		"sdk/server/server.go": `package server
type API struct{}
func NewAPI(args ...any) *API { return nil }
func Open(name string) *API { return nil }
func Handle[Req, Res any](api *API, method string) {}
`,
		"plugins/attic/backend/a.go": `package backend
import "fixture/sdk/server"

var shared *server.API

func registerOtherService() {
	shared = server.NewAPI("other")
	server.Handle[int, int](shared, "Other")
}
`,
		"plugins/attic/backend/b.go": `package backend
import "fixture/sdk/server"
func NewAPI(name string) *server.API { return nil }
func mount(name string) {
	var holder struct { api *server.API }
	holder.api = server.NewAPI("field")
	server.Handle[int, int](holder.api, "Field")
	other := server.NewAPI("other")
	server.Handle[int, int](other, "OtherLocal")
	shared = server.NewAPI("current")
	server.Handle[int, int](shared, "Shared")
	api := server.NewAPI("archive")
	server.Handle[int, int](api, "Assigned")
	api = server.NewAPI("records")
	server.Handle[int, int](api, "Reassigned")
	api = other
	server.Handle[int, int](api, "Alias")
	api = func() *server.API {
		api = server.NewAPI("temporary")
		return api
	}()
	server.Handle[int, int](api, "Initializer")
	register := func() {
		api := server.NewAPI("nested")
		server.Handle[int, int](api, "Nested")
	}
	register()
	first, _ := server.NewAPI("first"), server.NewAPI("second")
	server.Handle[int, int](first, "Multiple")
	server.Handle[int, int](server.NewAPI("archive"), "Direct")
	server.Handle[int, int](server.NewAPI(name), "Dynamic")
	server.Handle[int, int](server.NewAPI(42), "Numeric")
	server.Handle[int, int](server.NewAPI(), "Missing")
	server.Handle[int, int](server.NewAPI("archive", name), "Extra")
	server.Handle[int, int](NewAPI("archive"), "Foreign")
	server.Handle[int, int](server.Open("archive"), "Open")
	server.Handle[int, int](new(server.API), "Builtin")
	server.Handle[int, int](func(string) *server.API { return nil }("archive"), "Literal")
	server.Handle[int, int](nil, "Nil")
	func() {}()
}
`,
	})
	l := layout{root: dir, modulePath: "fixture/", serverPath: "fixture/sdk/server"}
	served, findings := listServedMethods(load.LoadFixture(t, dir), l)
	got := map[string]string{}
	for _, method := range served["attic"] {
		got[method.name] = method.service
	}
	want := map[string]string{
		"Other": "other", "OtherLocal": "other", "Shared": "current", "Assigned": "archive",
		"Reassigned": "records", "Alias": "", "Initializer": "", "Nested": "nested", "Multiple": "", "Direct": "archive",
		"Field": "", "Dynamic": "", "Numeric": "", "Missing": "", "Extra": "",
		"Foreign": "", "Open": "", "Builtin": "", "Literal": "", "Nil": "",
	}
	if len(findings) != 0 || !maps.Equal(got, want) {
		t.Fatalf("services = %v, findings = %v, want %v and no findings", got, findings, want)
	}
}

func TestContractBindings_ReportInvalidFilesAndManifests(t *testing.T) {
	const binding = `{"example.attic":"archive"}`
	dir := load.WriteTreeFixture(t, map[string]string{
		"plugins/empty/testdata/contracts.json":          "{}",
		"plugins/broken/testdata/contracts.json":         "{",
		"plugins/directory/testdata/contracts.json/file": "",
		"plugins/missing/testdata/contracts.json":        binding,
		"plugins/invalid/testdata/contracts.json":        binding,
		"plugins/invalid/manifest.json":                  "{",
		"plugins/attic/testdata/contracts.json":          binding,
		"plugins/attic/manifest.json":                    `{"services":["example.attic"]}`,
	})
	served := map[string][]servedMethod{
		"empty": nil, "broken": nil, "directory": nil, "missing": nil, "invalid": nil, "attic": nil, "unbound": nil,
	}
	bindings, findings := readContractBindings(layout{root: dir}, served)
	if want := []contractBinding{{plugin: "attic", service: "example.attic", contract: "archive"}}; !slices.Equal(bindings, want) {
		t.Errorf("bindings = %v, want %v", bindings, want)
	}
	slices.SortFunc(findings, func(a, b finding) int { return strings.Compare(a.place, b.place) })
	want := []finding{
		{place: "plugins/broken/testdata/contracts.json", text: "expected a nonempty service-to-contract map"},
		{place: "plugins/directory/testdata/contracts.json", text: "expected a nonempty service-to-contract map"},
		{place: "plugins/empty/testdata/contracts.json", text: "expected a nonempty service-to-contract map"},
		{place: "plugins/invalid/testdata/contracts.json", text: "cannot read the provider manifest"},
		{place: "plugins/missing/testdata/contracts.json", text: "cannot read the provider manifest"},
	}
	if !slices.Equal(findings, want) {
		t.Errorf("findings = %v, want %v", findings, want)
	}
}

func TestContractBindings_RequireDeclaredServicesAndSimpleNames(t *testing.T) {
	const file = "plugins/attic/testdata/contracts.json"
	services := []string{"", "empty", "path", "dots", "backslash", "valid"}
	declared := map[string]string{
		"": "archive", "unknown": "archive", "empty": "", "path": "archive/client", "dots": "archive.api", "backslash": `folder\api`,
		"valid": "archive",
	}
	bindings, findings := validateBindings("attic", file, declared, services)
	want := []contractBinding{{plugin: "attic", service: "valid", contract: "archive"}}
	if !slices.Equal(bindings, want) {
		t.Errorf("bindings = %v, want %v", bindings, want)
	}
	slices.SortFunc(findings, func(a, b finding) int { return strings.Compare(a.text, b.text) })
	problems := []finding{
		{place: file, text: "invalid contract binding for "},
		{place: file, text: "invalid contract binding for backslash"},
		{place: file, text: "invalid contract binding for dots"},
		{place: file, text: "invalid contract binding for empty"},
		{place: file, text: "invalid contract binding for path"},
		{place: file, text: "invalid contract binding for unknown"},
	}
	if !slices.Equal(findings, problems) {
		t.Errorf("findings = %v, want %v", findings, problems)
	}
}

func TestSharedContract_ReportsOnlyBoundCallsAndFailures(t *testing.T) {
	bindings := []contractBinding{{plugin: "attic", service: "example.attic", contract: "archive"}}
	served := map[string][]servedMethod{"attic": {
		{service: "example.attic", name: "Read"},
		{service: "example.attic", name: "Write"},
		{service: "example.other", name: "Other"},
	}}
	frontends := map[string]frontend{
		"attic": {Calls: []tsCall{{Method: "Local", Place: "ui/client.ts:1"}}},
		contractSDK: {
			Calls: []tsCall{
				{Method: "Write", Place: "src/contracts/archive-old/client.ts:1"},
				{Method: "Read", Place: "src/contracts/archive/client.ts:8"},
			},
			Failures: []tsFailure{
				{Place: "src/contracts/other/client.ts:1", Reason: "other failure"},
				{Place: "src/contracts/archive/client.ts:4", Reason: "unknown request"},
			},
		},
	}
	got := addContractCalls(served, frontends, bindings)
	want := []finding{
		{place: "libs/plugin/sdk-ts/src/contracts/archive/client.ts:4", text: "unknown request"},
		{place: "plugins/attic/testdata/contracts.json", text: "the SDK contract does not call Write"},
	}
	if !slices.Equal(got, want) {
		t.Errorf("findings = %v, want %v", got, want)
	}
	calls := frontends["attic"].Calls
	if len(calls) != 2 || calls[0].Method != "Local" || calls[1].Method != "Read" ||
		calls[1].Service != "example.attic" || calls[1].Place != "../../libs/plugin/sdk-ts/src/contracts/archive/client.ts:8" {
		t.Errorf("bound calls = %+v, want Local followed by the SDK Read call for example.attic", calls)
	}
}
