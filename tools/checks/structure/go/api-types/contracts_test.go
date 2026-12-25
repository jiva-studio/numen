package apitypes

import (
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
		if strings.Contains(item.place, "src/contracts/archive/") {
			got = append(got, item.text)
		}
	}
	slices.Sort(got)
	want := []string{
		"Read request.vaultId: Go has a string, TypeScript has a number",
		"Read response.sourceRevision: Go has a number, TypeScript has a string",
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
