// Package structsize is the check `go/struct-size`.
package structsize

import (
	"go/ast"
	"go/types"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/tools/checks/structure/go/load"
	"golang.org/x/tools/go/packages"
)

// structLimit is how many methods and fields one named type of a layer may have.
type structLimit struct {
	methods int
	fields  int
}

// The limits come from the target hexagon. A driven adapter wraps one technology behind two or three ports and
// a driving adapter serves one wire service of about ten calls, so twenty methods hold either with room;
// fifteen fields is what an adapter needs for the collaborators of one service (each a port of one to three
// methods) plus its state. A use case is one scenario: an Execute method, a few steps and the ports it
// requires, so twelve and twelve; a use case over that is cut by design. The composition root defines no object but Config. Embedded interfaces count the
// methods they give the type, and a function-typed field counts as a field, so a struct cannot meet the limit
// by embedding interfaces of five methods or by holding callbacks.
const (
	maxAdapterMethods = 20
	maxAdapterFields  = 15
	maxUseCaseMethods = 12
	maxUseCaseFields  = 12
)

func getStructLimit(rel string) (structLimit, bool) {
	switch {
	case load.IsUseCaseTestSupport(rel):
		return structLimit{}, false
	case load.IsWithin(rel, "usecase"):
		return structLimit{methods: maxUseCaseMethods, fields: maxUseCaseFields}, true
	case load.IsWithin(rel, "adapter"), load.IsWithin(rel, "internal/adapter"):
		return structLimit{methods: maxAdapterMethods, fields: maxAdapterFields}, true
	case load.IsWithin(rel, "container"):
		return structLimit{methods: maxAdapterMethods, fields: maxAdapterFields}, true
	}
	return structLimit{}, false
}

// maxConfigMethods is how many exported methods container.Config may have. Config is the one object the
// applications hold: it builds the wired parts and hands them out, and each exported method is a part
// the application reaches, so the number stays near what one application names.
const maxConfigMethods = 20

// sizeWalk reads the named types of one package against the limit of its layer.
type sizeWalk struct {
	pkg   *packages.Package
	limit structLimit
	found []load.Finding
	read  int
}

func (w *sizeWalk) visit(node ast.Node) bool {
	spec, ok := node.(*ast.TypeSpec)
	if !ok {
		return true
	}
	object, ok := w.pkg.TypesInfo.Defs[spec.Name].(*types.TypeName)
	if !ok || object.IsAlias() || types.IsInterface(object.Type()) {
		return true
	}
	named, ok := object.Type().(*types.Named)
	if !ok {
		return true
	}
	w.read++
	w.checkSize(spec, object, named)
	return true
}

func (w *sizeWalk) checkSize(spec *ast.TypeSpec, object *types.TypeName, named *types.Named) {
	methods := types.NewMethodSet(types.NewPointer(named)).Len()
	fields := 0
	if st, ok := named.Underlying().(*types.Struct); ok {
		fields = countStructFields(st, w.pkg.Types, map[*types.Struct]bool{})
	}
	if methods > w.limit.methods {
		w.found = append(w.found, load.NewFinding(w.pkg.Fset, spec.Name.Pos(),
			w.pkg.Types.Name()+"."+object.Name()+" has "+strconv.Itoa(methods)+" methods, more than "+strconv.Itoa(w.limit.methods)))
	}
	if fields > w.limit.fields {
		w.found = append(w.found, load.NewFinding(w.pkg.Fset, spec.Name.Pos(),
			w.pkg.Types.Name()+"."+object.Name()+" has "+strconv.Itoa(fields)+" fields, more than "+strconv.Itoa(w.limit.fields)))
	}
}

func getOversizedTypes(pkgs []*packages.Package, getLimit func(path string) (structLimit, bool)) ([]load.Finding, int) {
	walk := &sizeWalk{}
	for _, pkg := range pkgs {
		limit, ok := getLimit(pkg.PkgPath)
		if !ok {
			continue
		}
		walk.pkg, walk.limit = pkg, limit
		for _, file := range pkg.Syntax {
			if !ast.IsGenerated(file) {
				ast.Inspect(file, walk.visit)
			}
		}
	}
	return load.SortFindings(walk.found), walk.read
}

func getExportedMethodCount(pkgs []*packages.Package, pkgPath, name string) (int, bool) {
	for _, pkg := range pkgs {
		if pkg.PkgPath != pkgPath {
			continue
		}
		object, ok := pkg.Types.Scope().Lookup(name).(*types.TypeName)
		if !ok {
			return 0, false
		}
		set := types.NewMethodSet(types.NewPointer(object.Type()))
		count := 0
		for method := range set.Methods() {
			if method.Obj().Exported() {
				count++
			}
		}
		return count, true
	}
	return 0, false
}

// getPluginStructLimit gives the layers of a plugin backend the limits of the same layers of the kernel: a
// package of backend/usecase is a use case, backend/service is the driving adapter, backend/internal/adapter
// holds the driven adapters, and backend/wire and backend/assembly are the composition root.
func getPluginStructLimit(rel string) (structLimit, bool) {
	switch {
	case load.IsUseCaseTestSupport(rel):
		return structLimit{}, false
	case load.IsWithin(rel, "backend/usecase"):
		return structLimit{methods: maxUseCaseMethods, fields: maxUseCaseFields}, true
	case load.IsWithin(rel, "backend/service"), load.IsWithin(rel, "backend/internal/adapter"),
		load.IsWithin(rel, "backend/wire"), load.IsWithin(rel, "backend/assembly"):
		return structLimit{methods: maxAdapterMethods, fields: maxAdapterFields}, true
	}
	return structLimit{}, false
}

// getLibraryStructLimit gives every package of a library under libs/plugin or libs/shared the limit of an
// adapter: a library wraps one technology or one contract for the modules built from it. A package whose name
// ends in "test" is test support and is not read.
func getLibraryStructLimit(rel string) (structLimit, bool) {
	if strings.HasSuffix(rel[strings.LastIndex(rel, "/")+1:], "test") {
		return structLimit{}, false
	}
	return structLimit{methods: maxAdapterMethods, fields: maxAdapterFields}, true
}

// sizedModule is a module the rule reads, by its path from the repository root, and the limit of a package
// of it by the package's path inside the module.
type sizedModule struct {
	rel      string
	getLimit func(rel string) (structLimit, bool)
}

// listSizedModules returns the kernel, every plugin, and the libraries under libs/plugin and libs/shared.
func listSizedModules(t *testing.T, workspace load.WorkspacePackages) []sizedModule {
	t.Helper()
	root, err := filepath.Abs(load.RepoRootDir)
	if err != nil {
		t.Fatal(err)
	}
	var modules []sizedModule
	for dir := range workspace {
		rel, err := filepath.Rel(root, dir)
		if err != nil {
			t.Fatal(err)
		}
		rel = filepath.ToSlash(rel)
		switch {
		case rel == "libs/core/kernel":
			modules = append(modules, sizedModule{rel: rel, getLimit: getStructLimit})
		case strings.HasPrefix(rel, "plugins/"):
			modules = append(modules, sizedModule{rel: rel, getLimit: getPluginStructLimit})
		case strings.HasPrefix(rel, "libs/plugin/"), strings.HasPrefix(rel, "libs/shared/"):
			modules = append(modules, sizedModule{rel: rel, getLimit: getLibraryStructLimit})
		}
	}
	slices.SortFunc(modules, func(a, b sizedModule) int { return strings.Compare(a.rel, b.rel) })
	return modules
}

func hasModule(modules []sizedModule, prefix string) bool {
	return slices.ContainsFunc(modules, func(m sizedModule) bool { return load.IsWithin(m.rel, prefix) })
}

func Check(t *testing.T, workspace load.WorkspacePackages) {
	t.Helper()
	modules := listSizedModules(t, workspace)
	if !hasModule(modules, "libs/core/kernel") || !hasModule(modules, "plugins") || !hasModule(modules, "libs/plugin") || !hasModule(modules, "libs/shared") {
		t.Fatalf("%d modules read: the kernel, the plugins, libs/plugin or libs/shared is missing", len(modules))
	}
	read := 0
	for _, module := range modules {
		prefix := load.NumenRoot + module.rel
		found, count := getOversizedTypes(load.GetModulePackages(t, workspace, module.rel), func(path string) (structLimit, bool) {
			if !load.IsWithin(path, prefix) {
				return structLimit{}, false
			}
			return module.getLimit(strings.TrimPrefix(strings.TrimPrefix(path, prefix), "/"))
		})
		for _, one := range found {
			t.Errorf("%s: %s", one.Position, one.Name)
		}
		read += count
	}
	pkgs := load.GetModulePackages(t, workspace, "libs/core/kernel")
	count, ok := getExportedMethodCount(pkgs, load.CoreImportPath+"/container", "Config")
	if !ok {
		t.Fatal("container.Config is not declared: the rule on its methods is checked against nothing")
	}
	if count > maxConfigMethods {
		t.Errorf("container.Config has %d exported methods, more than %d", count, maxConfigMethods)
	}

	if read == 0 {
		t.Fatalf("%d types of the adapters, the container and the use cases read: the rule is checked against nothing", read)
	}
}

func countStructFields(shape *types.Struct, home *types.Package, visiting map[*types.Struct]bool) int {
	if visiting[shape] {
		return 0
	}
	visiting[shape] = true
	defer delete(visiting, shape)
	count := 0
	for field := range shape.Fields() {
		if inner, ok := getGroupedStruct(field, home); ok {
			count += countStructFields(inner, home, visiting)
			continue
		}
		count++
	}
	return count
}

func getGroupedStruct(field *types.Var, home *types.Package) (*types.Struct, bool) {
	t := field.Type()
	if pointer, ok := types.Unalias(t).(*types.Pointer); ok {
		t = pointer.Elem()
	}
	named, ok := types.Unalias(t).(*types.Named)
	if !ok || !field.Embedded() && named.Obj().Pkg() != home {
		return nil, false
	}
	shape, ok := named.Underlying().(*types.Struct)
	return shape, ok
}
