package deadexports

import (
	"go/ast"
	"go/token"
	"go/types"
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/tools/go/packages"
)

func TestDeadExportsGoUsage_KeysAndHelpers(t *testing.T) {
	realRoot := t.TempDir()
	linkRoot := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(realRoot, linkRoot); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(realRoot, "libs", "sdk", "a.go")
	if err := os.MkdirAll(filepath.Dir(target), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(target, []byte("package sdk\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	resolvedRoot, err := filepath.EvalSymlinks(realRoot)
	if err != nil {
		t.Fatal(err)
	}

	l := layout{
		root:        resolvedRoot,
		modulePath:  "example.com/repo/",
		sdkGoPath:   "example.com/repo/libs/sdk",
		connectPath: "example.com/repo/libs/proto/connect",
	}

	if got := l.getRelative(filepath.Join(linkRoot, "libs", "sdk", "a.go")); got != "libs/sdk/a.go" {
		t.Errorf("getRelative(symlink) = %q, want libs/sdk/a.go", got)
	}
	if got := l.getRelative("relative/only.go"); got != "" {
		t.Errorf("getRelative(relative) = %q, want empty", got)
	}
	if got := l.getShortName("example.com/repo/libs/sdk/x"); got != "libs/sdk/x" {
		t.Errorf("getShortName = %q, want libs/sdk/x", got)
	}

	// getGoTargetKey edge cases.
	if got := l.getGoTargetKey(nil); got != "" {
		t.Errorf("nil obj = %q", got)
	}
	if got := l.getGoTargetKey(types.Universe.Lookup("error")); got != "" {
		t.Errorf("universe obj = %q", got)
	}

	otherPkg := types.NewPackage("example.com/other", "other")
	if got := l.getGoTargetKey(types.NewVar(token.NoPos, otherPkg, "X", types.Typ[types.Int])); got != "" {
		t.Errorf("outside sdk = %q", got)
	}

	connectPkg := types.NewPackage(l.connectPath, "connect")
	if got := l.getGoTargetKey(types.NewVar(token.NoPos, connectPkg, "V", types.Typ[types.Int])); got != "" {
		t.Errorf("non-func in connect = %q", got)
	}
	clientNamed := types.NewNamed(types.NewTypeName(token.NoPos, connectPkg, "VaultServiceClient", nil), types.NewStruct(nil, nil), nil)
	rpcFn := types.NewFunc(token.NoPos, connectPkg, "List", types.NewSignatureType(types.NewVar(token.NoPos, connectPkg, "", clientNamed), nil, nil, nil, nil, false))
	if got := l.getGoTargetKey(rpcFn); got != "rpc:VaultService.List" {
		t.Errorf("rpc key = %q, want rpc:VaultService.List", got)
	}
	nonClientNamed := types.NewNamed(types.NewTypeName(token.NoPos, connectPkg, "Helper", nil), types.NewStruct(nil, nil), nil)
	nonRPCFn := types.NewFunc(token.NoPos, connectPkg, "Run", types.NewSignatureType(types.NewVar(token.NoPos, connectPkg, "", nonClientNamed), nil, nil, nil, nil, false))
	if got := getRPCKey(nonRPCFn); got != "" {
		t.Errorf("non-ServiceClient rpc key = %q, want empty", got)
	}
	unexportedClient := types.NewNamed(types.NewTypeName(token.NoPos, connectPkg, "vaultServiceClient", nil), types.NewStruct(nil, nil), nil)
	unexportedRPC := types.NewFunc(token.NoPos, connectPkg, "List", types.NewSignatureType(types.NewVar(token.NoPos, connectPkg, "", unexportedClient), nil, nil, nil, nil, false))
	if got := getRPCKey(unexportedRPC); got != "" {
		t.Errorf("unexported rpc key = %q, want empty", got)
	}

	// SDK package objects: package-level func, type, var, const, method, local var.
	sdkPkg := types.NewPackage(l.sdkGoPath+"/sub", "sub")
	sdkVar := types.NewVar(token.NoPos, sdkPkg, "Default", types.Typ[types.Int])
	sdkPkg.Scope().Insert(sdkVar)
	if got := l.getGoTargetKey(sdkVar); got == "" {
		t.Error("sdk package var key should be non-empty")
	}
	localScope := types.NewScope(sdkPkg.Scope(), token.NoPos, token.NoPos, "fn")
	localVar := types.NewVar(token.NoPos, sdkPkg, "Local", types.Typ[types.Int])
	localScope.Insert(localVar)
	if got := l.getGoTargetKey(localVar); got != "" {
		t.Errorf("local var key = %q, want empty", got)
	}
	sdkType := types.NewNamed(types.NewTypeName(token.NoPos, sdkPkg, "Client", nil), types.NewStruct(nil, nil), nil)
	sdkMethod := types.NewFunc(token.NoPos, sdkPkg, "Ping", types.NewSignatureType(types.NewVar(token.NoPos, sdkPkg, "", sdkType), nil, nil, nil, nil, false))
	if got := l.getGoTargetKey(sdkMethod); got != getGoKey(sdkPkg.Path(), "Client.Ping") {
		t.Errorf("sdk method key = %q", got)
	}
	anonMethod := types.NewFunc(token.NoPos, sdkPkg, "Anon", types.NewSignatureType(types.NewVar(token.NoPos, sdkPkg, "", types.NewStruct(nil, nil)), nil, nil, nil, nil, false))
	if got := l.getGoTargetKey(anonMethod); got != "" {
		t.Errorf("anon receiver method key = %q, want empty", got)
	}

	// listGoItems skips internal packages and non-SDK packages; listRPCItems skips non-interface/non-client types.
	internalPkg := &packages.Package{PkgPath: l.sdkGoPath + "/internal/secret", Types: types.NewPackage(l.sdkGoPath+"/internal/secret", "secret")}
	if items := l.listGoItems(internalPkg); items != nil {
		t.Errorf("internal sdk items = %v, want nil", items)
	}
	if items := l.listGoItems(&packages.Package{PkgPath: "example.com/other", Types: otherPkg}); items != nil {
		t.Errorf("non-sdk items = %v, want nil", items)
	}

	// listTypes, addItems, addUses deduplication, and nil guards.
	if roots := listTypes([]*packages.Package{{}, {Types: sdkPkg}}); len(roots) != 1 {
		t.Errorf("listTypes = %d, want 1", len(roots))
	}
	var found usage
	seenItems := map[string]bool{}
	addItems(&found, seenItems, []item{{Key: "k1"}, {Key: "k1"}, {Key: "k2"}})
	if len(found.items) != 2 {
		t.Errorf("addItems = %d, want 2", len(found.items))
	}
	seenUses := map[use]bool{}
	addUses(&found, seenUses, []use{{target: "k1"}, {target: "k1"}, {target: "k2"}})
	if len(found.uses) != 2 {
		t.Errorf("addUses = %d, want 2", len(found.uses))
	}

	// getGoDeclKey and getValueSpecUser.
	pkgInfo := &packages.Package{PkgPath: sdkPkg.Path(), TypesInfo: &types.Info{Defs: map[*ast.Ident]types.Object{}}}
	if got := getGoDeclKey(pkgInfo, nil); got != "" {
		t.Errorf("nil ident = %q", got)
	}
	if got := getGoDeclKey(pkgInfo, ast.NewIdent("_")); got != "" {
		t.Errorf("blank ident = %q", got)
	}
	methodIdent := ast.NewIdent("Ping")
	pkgInfo.TypesInfo.Defs[methodIdent] = sdkMethod
	if got := getGoDeclKey(pkgInfo, methodIdent); got != getGoKey(sdkPkg.Path(), "Client.Ping") {
		t.Errorf("method decl key = %q", got)
	}
	anonIdent := ast.NewIdent("Anon")
	pkgInfo.TypesInfo.Defs[anonIdent] = anonMethod
	if got := getGoDeclKey(pkgInfo, anonIdent); got != "" {
		t.Errorf("anon method decl key = %q, want empty", got)
	}
	if got := getValueSpecUser(pkgInfo, &ast.ValueSpec{Names: []*ast.Ident{ast.NewIdent("_")}}); got != "" {
		t.Errorf("blank ValueSpec user = %q, want empty", got)
	}
	if got := getValueSpecUser(pkgInfo, &ast.ValueSpec{Names: []*ast.Ident{ast.NewIdent("_"), ast.NewIdent("Val")}}); got != getGoKey(sdkPkg.Path(), "Val") {
		t.Errorf("ValueSpec user = %q", got)
	}

	// collectTestUses and collectModuleUsage skip packages with nil metadata.
	l.collectTestUses(&packages.Package{}, &found, seenUses)
	l.collectModuleUsage([]*packages.Package{{PkgPath: "nil-meta"}}, &found, seenItems, seenUses, map[string]bool{})

	// listScopeTypes skips aliases and generic types.
	scopePkg := types.NewPackage("example.com/s", "s")
	plain := types.NewNamed(types.NewTypeName(token.NoPos, scopePkg, "Plain", nil), types.NewStruct(nil, nil), nil)
	scopePkg.Scope().Insert(plain.Obj())
	scopePkg.Scope().Insert(types.NewTypeName(token.NoPos, scopePkg, "Alias", plain))
	generic := types.NewNamed(types.NewTypeName(token.NoPos, scopePkg, "Box", nil), types.NewStruct(nil, nil), nil)
	generic.SetTypeParams([]*types.TypeParam{types.NewTypeParam(types.NewTypeName(token.NoPos, scopePkg, "T", nil), nil)})
	scopePkg.Scope().Insert(generic.Obj())
	if got := listScopeTypes(scopePkg.Scope()); len(got) != 1 || got[0] != plain {
		t.Errorf("listScopeTypes = %v, want [Plain]", got)
	}

	// listAnswerEdges when concrete does not implement interface vs when it does.
	pingSig := types.NewSignatureType(nil, nil, nil, nil, nil, false)
	ifaceMethod := types.NewFunc(token.NoPos, sdkPkg, "Ping", pingSig)
	iface := types.NewInterfaceType([]*types.Func{ifaceMethod}, nil).Complete()
	if edges := l.listAnswerEdges(plain, iface, func(types.Object) string { return "u" }); edges != nil {
		t.Errorf("non-implementing edges = %v, want nil", edges)
	}
	sdkType.AddMethod(sdkMethod)
	edges := l.listAnswerEdges(sdkType, iface, func(types.Object) string { return "iface:Ping" })
	if len(edges) != 1 || edges[0][1] != "iface:Ping" {
		t.Errorf("implementing edges = %v, want 1 edge", edges)
	}
}
