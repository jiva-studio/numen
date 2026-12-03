package deadexports

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"path/filepath"
	"slices"
	"strings"

	"github.com/jiva-studio/numen/tools/checks/structure/go/load"
	"golang.org/x/tools/go/packages"
)

func (l layout) getGoTargetKey(obj types.Object) string {
	if obj == nil || obj.Pkg() == nil {
		return ""
	}
	pkgPath := obj.Pkg().Path()
	fn, isFunc := obj.(*types.Func)
	if isFunc {
		fn = fn.Origin()
	}
	if pkgPath == l.connectPath {
		if !isFunc {
			return ""
		}
		return getRPCKey(fn)
	}
	if !load.IsWithin(pkgPath, l.sdkGoPath) {
		return ""
	}
	if isFunc && isMethod(fn) {
		recv := getReceiverName(fn)
		if recv == "" {
			return ""
		}
		return getGoKey(pkgPath, recv+"."+fn.Name())
	}
	if obj.Parent() != obj.Pkg().Scope() {
		return ""
	}
	switch obj.(type) {
	case *types.Func, *types.TypeName, *types.Var, *types.Const:
		return getGoKey(pkgPath, obj.Name())
	}
	return ""
}

func getRPCKey(fn *types.Func) string {
	recv := getReceiverName(fn)
	if !isExportedName(recv) || !strings.HasSuffix(recv, "ServiceClient") {
		return ""
	}
	return "rpc:" + strings.TrimSuffix(recv, "Client") + "." + fn.Name()
}

func (l layout) getRelative(file string) string {
	if resolved, err := filepath.EvalSymlinks(file); err == nil {
		file = resolved
	}
	rel, err := filepath.Rel(l.root, file)
	if err != nil {
		return ""
	}
	return filepath.ToSlash(rel)
}

func (l layout) getShortName(pkgPath string) string {
	return strings.TrimPrefix(pkgPath, l.modulePath)
}

func collectGoUsage(modules [][]*packages.Package, l layout) usage {
	var found usage
	seenItems := map[string]bool{}
	seenUses := map[use]bool{}
	seenPairs := map[string]bool{}
	for _, pkgs := range modules {
		l.collectModuleUsage(pkgs, &found, seenItems, seenUses, seenPairs)
	}
	return found
}

func (l layout) collectModuleUsage(pkgs []*packages.Package, found *usage, seenItems map[string]bool, seenUses map[use]bool, seenPairs map[string]bool) {
	tests, production := splitTestVariants(pkgs)
	for _, pkg := range tests {
		l.collectTestUses(pkg, found, seenUses)
	}
	sdkTypes := l.listSDKTypes(listTypes(production))
	for _, pkg := range production {
		if pkg.Types == nil || pkg.TypesInfo == nil || pkg.Fset == nil {
			continue
		}
		addItems(found, seenItems, l.listGoItems(pkg))
		for _, file := range pkg.Syntax {
			rel := l.getRelative(pkg.Fset.Position(file.Pos()).Filename)
			addUses(found, seenUses, l.listGoUses(pkg, file, rel))
		}
		if load.IsWithin(pkg.PkgPath, l.sdkGoPath) {
			found.edges = append(found.edges, l.listDispatchEdges(pkg, seenPairs)...)
		} else if pkg.PkgPath != l.connectPath {
			found.edges = append(found.edges, l.listOwnInterfaceEdges(pkg, sdkTypes)...)
		}
	}
}

func splitTestVariants(pkgs []*packages.Package) (tests, production []*packages.Package) {
	for _, pkg := range pkgs {
		if load.IsTestVariant(pkg) {
			tests = append(tests, pkg)
		} else {
			production = append(production, pkg)
		}
	}
	return tests, production
}

func listTypes(pkgs []*packages.Package) []*types.Package {
	var roots []*types.Package
	for _, pkg := range pkgs {
		if pkg.Types != nil {
			roots = append(roots, pkg.Types)
		}
	}
	return roots
}

func addItems(found *usage, seenItems map[string]bool, items []item) {
	for _, one := range items {
		if !seenItems[one.Key] {
			seenItems[one.Key] = true
			found.items = append(found.items, one)
		}
	}
}

func addUses(found *usage, seenUses map[use]bool, uses []use) {
	for _, one := range uses {
		if !seenUses[one] {
			seenUses[one] = true
			found.uses = append(found.uses, one)
		}
	}
}

func (l layout) collectTestUses(pkg *packages.Package, found *usage, seenUses map[use]bool) {
	if pkg.Types == nil || pkg.TypesInfo == nil || pkg.Fset == nil {
		return
	}
	for _, file := range pkg.Syntax {
		name := pkg.Fset.Position(file.Pos()).Filename
		if !strings.HasSuffix(name, "_test.go") {
			continue
		}
		for _, one := range l.listGoUses(pkg, file, l.getRelative(name)) {
			if l.isSupportKey(one.target) && !seenUses[one] {
				seenUses[one] = true
				found.testUses = append(found.testUses, one)
			}
		}
	}
}

func (l layout) listGoItems(pkg *packages.Package) []item {
	if pkg.PkgPath == l.connectPath {
		return l.listRPCItems(pkg)
	}
	if !load.IsWithin(pkg.PkgPath, l.sdkGoPath) || slices.Contains(strings.Split(pkg.PkgPath, "/"), "internal") {
		return nil
	}
	scope := pkg.Types.Scope()
	var found []item
	for _, name := range scope.Names() {
		object := scope.Lookup(name)
		if !object.Exported() {
			continue
		}
		switch object.(type) {
		case *types.Func, *types.TypeName:
			found = append(found, item{
				Key:      getGoKey(pkg.PkgPath, name),
				Name:     l.getShortName(pkg.PkgPath) + "." + name,
				Position: l.getPosition(pkg.Fset, object.Pos()),
			})
		}
	}
	return found
}

func (l layout) listRPCItems(pkg *packages.Package) []item {
	scope := pkg.Types.Scope()
	var found []item
	for _, name := range scope.Names() {
		object, ok := scope.Lookup(name).(*types.TypeName)
		if !ok || !object.Exported() || !strings.HasSuffix(name, "ServiceClient") {
			continue
		}
		iface, ok := object.Type().Underlying().(*types.Interface)
		if !ok {
			continue
		}
		for method := range iface.Methods() {
			if key := l.getGoTargetKey(method); key != "" {
				found = append(found, item{Key: key, Name: strings.TrimPrefix(key, "rpc:"), Position: l.getPosition(pkg.Fset, method.Pos())})
			}
		}
	}
	return found
}

func (l layout) getPosition(fset *token.FileSet, pos token.Pos) string {
	position := fset.Position(pos)
	return fmt.Sprintf("%s:%d", l.getRelative(position.Filename), position.Line)
}

func getGoDeclKey(pkg *packages.Package, name *ast.Ident) string {
	if name == nil || name.Name == "_" {
		return ""
	}
	object := pkg.TypesInfo.Defs[name]
	if fn, ok := object.(*types.Func); ok && isMethod(fn) {
		recv := getReceiverName(fn)
		if recv == "" {
			return ""
		}
		return getGoKey(pkg.PkgPath, recv+"."+name.Name)
	}
	return getGoKey(pkg.PkgPath, name.Name)
}

func (l layout) listGoUses(pkg *packages.Package, file *ast.File, rel string) []use {
	var found []use
	for _, decl := range file.Decls {
		switch current := decl.(type) {
		case *ast.FuncDecl:
			found = append(found, l.listNodeUses(pkg, current, rel, getGoDeclKey(pkg, current.Name))...)
		case *ast.GenDecl:
			if current.Tok == token.IMPORT {
				continue
			}
			for _, spec := range current.Specs {
				switch one := spec.(type) {
				case *ast.TypeSpec:
					found = append(found, l.listNodeUses(pkg, one, rel, getGoDeclKey(pkg, one.Name))...)
				case *ast.ValueSpec:
					found = append(found, l.listNodeUses(pkg, one, rel, getValueSpecUser(pkg, one))...)
				}
			}
		}
	}
	return found
}

func getValueSpecUser(pkg *packages.Package, spec *ast.ValueSpec) string {
	for _, name := range spec.Names {
		if user := getGoDeclKey(pkg, name); user != "" {
			return user
		}
	}
	return ""
}

func (l layout) listNodeUses(pkg *packages.Package, node ast.Node, rel, user string) []use {
	var found []use
	ast.Inspect(node, func(n ast.Node) bool {
		ident, ok := n.(*ast.Ident)
		if !ok {
			return true
		}
		object := pkg.TypesInfo.Uses[ident]
		target := l.getGoTargetKey(object)
		if target == "" {
			target = l.getOwnInterfaceMethodKey(object)
		}
		if target != "" {
			found = append(found, use{target: target, file: rel, user: user})
		}
		return true
	})
	return found
}

func listScopeTypes(scope *types.Scope) []*types.Named {
	var named []*types.Named
	for _, name := range scope.Names() {
		object, ok := scope.Lookup(name).(*types.TypeName)
		if !ok || object.IsAlias() {
			continue
		}
		if one, ok := object.Type().(*types.Named); ok && one.TypeParams().Len() == 0 {
			named = append(named, one)
		}
	}
	return named
}

func (l layout) listAnswerEdges(concrete *types.Named, iface *types.Interface, getUser func(types.Object) string) [][2]string {
	pointer := types.NewPointer(concrete)
	if !types.Implements(concrete, iface) && !types.Implements(pointer, iface) {
		return nil
	}
	var edges [][2]string
	for method := range iface.Methods() {
		user := getUser(method)
		answer, _, _ := types.LookupFieldOrMethod(pointer, true, method.Pkg(), method.Name())
		fn, ok := answer.(*types.Func)
		if !ok || user == "" {
			continue
		}
		if target := l.getGoTargetKey(fn); target != "" && target != user {
			edges = append(edges, [2]string{target, user})
		}
	}
	return edges
}

func (l layout) listDispatchEdges(pkg *packages.Package, seenPairs map[string]bool) [][2]string {
	named := listScopeTypes(pkg.Types.Scope())
	for _, imported := range pkg.Types.Imports() {
		if load.IsWithin(imported.Path(), l.sdkGoPath) {
			named = append(named, listScopeTypes(imported.Scope())...)
		}
	}
	var edges [][2]string
	for _, ifaceType := range named {
		iface, ok := ifaceType.Underlying().(*types.Interface)
		if !ok || iface.NumMethods() == 0 {
			continue
		}
		for _, concrete := range named {
			if types.IsInterface(concrete) {
				continue
			}
			pair := concrete.Obj().Pkg().Path() + "." + concrete.Obj().Name() + "|" + ifaceType.Obj().Pkg().Path() + "." + ifaceType.Obj().Name()
			if seenPairs[pair] {
				continue
			}
			seenPairs[pair] = true
			edges = append(edges, l.listAnswerEdges(concrete, iface, l.getGoTargetKey)...)
		}
	}
	return edges
}

func (l layout) getOwnInterfaceMethodKey(obj types.Object) string {
	fn, ok := obj.(*types.Func)
	if !ok || fn.Pkg() == nil || !isMethod(fn) {
		return ""
	}
	pkgPath := fn.Pkg().Path()
	if !strings.HasPrefix(pkgPath, l.modulePath) || pkgPath == l.connectPath || load.IsWithin(pkgPath, l.sdkGoPath) {
		return ""
	}
	sig, ok := fn.Type().(*types.Signature)
	if !ok || !types.IsInterface(sig.Recv().Type()) {
		return ""
	}
	name := getReceiverName(fn)
	if name == "" {
		return ""
	}
	return getGoKey(pkgPath, name+"."+fn.Name())
}

func (l layout) listSDKTypes(roots []*types.Package) []*types.Named {
	var named []*types.Named
	seen := map[string]bool{}
	var walk func(one *types.Package)
	walk = func(one *types.Package) {
		if seen[one.Path()] {
			return
		}
		seen[one.Path()] = true
		if load.IsWithin(one.Path(), l.sdkGoPath) {
			named = append(named, listConcreteTypes(one.Scope())...)
		}
		for _, imported := range one.Imports() {
			walk(imported)
		}
	}
	for _, root := range roots {
		walk(root)
	}
	return named
}

func listConcreteTypes(scope *types.Scope) []*types.Named {
	var named []*types.Named
	for _, typ := range listScopeTypes(scope) {
		if !types.IsInterface(typ) {
			named = append(named, typ)
		}
	}
	return named
}

func (l layout) listOwnInterfaceEdges(pkg *packages.Package, sdkTypes []*types.Named) [][2]string {
	var interfaces []*types.Interface
	for _, typ := range listScopeTypes(pkg.Types.Scope()) {
		if iface, ok := typ.Underlying().(*types.Interface); ok && iface.NumMethods() > 0 {
			interfaces = append(interfaces, iface)
		}
	}
	if len(interfaces) == 0 {
		return nil
	}
	var edges [][2]string
	for _, iface := range interfaces {
		for _, concrete := range sdkTypes {
			edges = append(edges, l.listAnswerEdges(concrete, iface, l.getOwnInterfaceMethodKey)...)
		}
	}
	return edges
}
