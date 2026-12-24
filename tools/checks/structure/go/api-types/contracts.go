package apitypes

import (
	"encoding/json"
	"errors"
	"go/ast"
	"go/constant"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"golang.org/x/tools/go/packages"
)

const contractSDK = "libs/plugin/sdk-ts"

// readService follows the API variable to the server.NewAPI call that supplied it.
func readService(site goSite, serverPath string) string {
	arg := ast.Unparen(site.call.Args[0])
	if call, ok := arg.(*ast.CallExpr); ok {
		return getServiceName(site.pkg, call, serverPath)
	}
	id, ok := arg.(*ast.Ident)
	if !ok {
		return ""
	}
	object := site.pkg.TypesInfo.ObjectOf(id)
	var service string
	for _, file := range site.pkg.Syntax {
		ast.Inspect(file, func(node ast.Node) bool {
			assignment, ok := node.(*ast.AssignStmt)
			if !ok || len(assignment.Lhs) != 1 || len(assignment.Rhs) != 1 {
				return true
			}
			name, ok := assignment.Lhs[0].(*ast.Ident)
			if !ok || site.pkg.TypesInfo.ObjectOf(name) != object {
				return true
			}
			if call, ok := assignment.Rhs[0].(*ast.CallExpr); ok {
				service = getServiceName(site.pkg, call, serverPath)
			}
			return false
		})
	}
	return service
}

func getServiceName(pkg *packages.Package, call *ast.CallExpr, serverPath string) string {
	id := getCalleeIdent(call.Fun)
	if id == nil || len(call.Args) != 1 {
		return ""
	}
	fn := pkg.TypesInfo.Uses[id]
	if fn == nil || fn.Pkg() == nil || fn.Pkg().Path() != serverPath || fn.Name() != "NewAPI" {
		return ""
	}
	value := pkg.TypesInfo.Types[call.Args[0]].Value
	if value == nil || value.Kind() != constant.String {
		return ""
	}
	return constant.StringVal(value)
}

type contractBinding struct {
	plugin   string
	service  string
	contract string
}

// readContractBindings reads each provider's service-to-contract map and verifies its manifest.
func readContractBindings(l layout, served map[string][]servedMethod) ([]contractBinding, []finding) {
	var bindings []contractBinding
	var findings []finding
	for plugin := range served {
		dir := path.Join("plugins", plugin)
		file := path.Join(dir, "testdata/contracts.json")
		raw, err := os.ReadFile(filepath.Join(l.root, filepath.FromSlash(file)))
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		var declared map[string]string
		if err != nil || json.Unmarshal(raw, &declared) != nil || len(declared) == 0 {
			findings = append(findings, finding{place: file, text: "expected a nonempty service-to-contract map"})
			continue
		}
		manifest, err := os.ReadFile(filepath.Join(l.root, filepath.FromSlash(dir), "manifest.json"))
		var services struct {
			Services []string `json:"services"`
		}
		if err != nil || json.Unmarshal(manifest, &services) != nil {
			findings = append(findings, finding{place: file, text: "cannot read the provider manifest"})
			continue
		}
		for service, contract := range declared {
			if service == "" || !slices.Contains(services.Services, service) || contract == "" || path.Base(contract) != contract || strings.ContainsAny(contract, ".\\") {
				findings = append(findings, finding{place: file, text: "invalid contract binding for " + service})
				continue
			}
			bindings = append(bindings, contractBinding{plugin: plugin, service: service, contract: contract})
		}
	}
	return bindings, findings
}

// addContractCalls keeps shared client calls bound to the service that registered each method.
func addContractCalls(served map[string][]servedMethod, frontends map[string]frontend, bindings []contractBinding) []finding {
	var findings []finding
	sdk := frontends[contractSDK]
	for _, binding := range bindings {
		prefix := "src/contracts/" + binding.contract + "/"
		dir := "../../" + contractSDK + "/"
		file := path.Join("plugins", binding.plugin, "testdata/contracts.json")
		methods := slices.DeleteFunc(slices.Clone(served[binding.plugin]), func(one servedMethod) bool { return one.service != binding.service })
		side := frontends[binding.plugin]
		count := 0
		for _, call := range sdk.Calls {
			if !strings.HasPrefix(call.Place, prefix) {
				continue
			}
			count++
			call.Place = dir + call.Place
			call.Service = binding.service
			side.Calls = append(side.Calls, call)
		}
		for _, failure := range sdk.Failures {
			if strings.HasPrefix(failure.Place, prefix) {
				findings = append(findings, finding{place: path.Join(contractSDK, failure.Place), text: failure.Reason})
			}
		}
		if count == 0 {
			findings = append(findings, finding{place: file, text: "the SDK contract " + binding.contract + " has no typed calls"})
		}
		for _, method := range methods {
			if !slices.ContainsFunc(sdk.Calls, func(call tsCall) bool { return strings.HasPrefix(call.Place, prefix) && call.Method == method.name }) {
				findings = append(findings, finding{place: file, text: "the SDK contract does not call " + method.name})
			}
		}
		frontends[binding.plugin] = side
	}
	return findings
}
