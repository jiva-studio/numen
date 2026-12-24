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

func readService(site goSite, serverPath string) string {
	arg := ast.Unparen(site.call.Args[0])
	if call, ok := arg.(*ast.CallExpr); ok {
		return getServiceName(site.pkg, call, serverPath)
	}
	id, ok := arg.(*ast.Ident)
	if !ok {
		return ""
	}
	for _, file := range site.pkg.Syntax {
		if file.Pos() <= site.call.Pos() && site.call.Pos() < file.End() {
			return readAssignedService(site, file, id, serverPath)
		}
	}
	return ""
}

func readAssignedService(site goSite, file *ast.File, id *ast.Ident, serverPath string) string {
	object := site.pkg.TypesInfo.ObjectOf(id)
	var service string
	ast.Inspect(file, func(node ast.Node) bool {
		if node == nil || node.Pos() >= site.call.Pos() {
			return false
		}
		assignment, ok := node.(*ast.AssignStmt)
		if !ok || len(assignment.Lhs) != 1 || len(assignment.Rhs) != 1 {
			return true
		}
		name, ok := assignment.Lhs[0].(*ast.Ident)
		if !ok || site.pkg.TypesInfo.ObjectOf(name) != object {
			return true
		}
		service = ""
		if call, ok := assignment.Rhs[0].(*ast.CallExpr); ok {
			service = getServiceName(site.pkg, call, serverPath)
		}
		return false
	})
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

func readContractBindings(l layout, served map[string][]servedMethod) ([]contractBinding, []finding) {
	var bindings []contractBinding
	var findings []finding
	for plugin := range served {
		declared, problems := readPluginBindings(l.root, plugin)
		bindings = append(bindings, declared...)
		findings = append(findings, problems...)
	}
	return bindings, findings
}

func readPluginBindings(root, plugin string) ([]contractBinding, []finding) {
	dir := path.Join("plugins", plugin)
	file := path.Join(dir, "testdata/contracts.json")
	raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(file)))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	var declared map[string]string
	if err != nil || json.Unmarshal(raw, &declared) != nil || len(declared) == 0 {
		return nil, []finding{{place: file, text: "expected a nonempty service-to-contract map"}}
	}
	manifest, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(dir), "manifest.json"))
	var services struct {
		Services []string `json:"services"`
	}
	if err != nil || json.Unmarshal(manifest, &services) != nil {
		return nil, []finding{{place: file, text: "cannot read the provider manifest"}}
	}
	return validateBindings(plugin, file, declared, services.Services)
}

func validateBindings(plugin, file string, declared map[string]string, services []string) ([]contractBinding, []finding) {
	var bindings []contractBinding
	var findings []finding
	for service, contract := range declared {
		if service == "" || !slices.Contains(services, service) || contract == "" || path.Base(contract) != contract || strings.ContainsAny(contract, ".\\") {
			findings = append(findings, finding{place: file, text: "invalid contract binding for " + service})
			continue
		}
		bindings = append(bindings, contractBinding{plugin: plugin, service: service, contract: contract})
	}
	return bindings, findings
}

func addContractCalls(served map[string][]servedMethod, frontends map[string]frontend, bindings []contractBinding) []finding {
	var findings []finding
	sdk := frontends[contractSDK]
	for _, binding := range bindings {
		calls, problems := readContractCalls(sdk, binding)
		findings = append(findings, problems...)
		findings = append(findings, checkContractMethods(served[binding.plugin], binding, calls)...)
		side := frontends[binding.plugin]
		side.Calls = append(side.Calls, calls...)
		frontends[binding.plugin] = side
	}
	return findings
}

func readContractCalls(sdk frontend, binding contractBinding) ([]tsCall, []finding) {
	prefix := "src/contracts/" + binding.contract + "/"
	var calls []tsCall
	var findings []finding
	for _, call := range sdk.Calls {
		if strings.HasPrefix(call.Place, prefix) {
			call.Place = "../../" + contractSDK + "/" + call.Place
			call.Service = binding.service
			calls = append(calls, call)
		}
	}
	for _, failure := range sdk.Failures {
		if strings.HasPrefix(failure.Place, prefix) {
			findings = append(findings, finding{place: path.Join(contractSDK, failure.Place), text: failure.Reason})
		}
	}
	return calls, findings
}

func checkContractMethods(methods []servedMethod, binding contractBinding, calls []tsCall) []finding {
	file := path.Join("plugins", binding.plugin, "testdata/contracts.json")
	var findings []finding
	if len(calls) == 0 {
		findings = append(findings, finding{place: file, text: "the SDK contract " + binding.contract + " has no typed calls"})
	}
	for _, method := range methods {
		if method.service == binding.service && !slices.ContainsFunc(calls, func(call tsCall) bool { return call.Method == method.name }) {
			findings = append(findings, finding{place: file, text: "the SDK contract does not call " + method.name})
		}
	}
	return findings
}
