package load

import (
	"go/ast"
	"go/types"
	"strings"
	"testing"

	"golang.org/x/tools/go/packages"
)

func TestAdapterRoleHelpersOnTypedFixture(t *testing.T) {
	dir := WriteTreeFixture(t, map[string]string{
		"port/store/store.go": `package store
type Repo interface { Save(id string) error }
type Empty interface{}
type Constraint interface{ ~int | ~string }
type ConstraintWithMethod interface {
	~int
	Save(id string) error
}
type Alias = Repo
type ConcreteImpl struct{}
func (ConcreteImpl) Save(string) error { return nil }
`,
		"domain/model/model.go": `package model
type DomainPort interface { Read() error }
type Holder struct { p DomainPort }
`,
		"usecase/save/save.go": `package save
import (
	"fixture/domain/model"
	"fixture/port/store"
)
type Notifier interface { Notify() }
type StructOnlyPort interface { Emit() }
type Unused interface { Ping() }
type UnusedUnexported interface { Hide() }
type UnusedMethod interface { Run() }
type EmptyUseCaseIface interface{}
type ConstraintUseCaseIface interface {
	~string
	Run()
}
type NotStruct int
type (
	AliasHelper = int
	Service struct {
		repo     store.Repo
		notifier *Notifier
		items    []Notifier
		emitter  StructOnlyPort
		domainP  model.DomainPort
		empty    EmptyUseCaseIface
		plain    int
	}
)
const version = 1
func New(r store.Repo, n Notifier) *Service { return &Service{repo: r, notifier: &n} }
func helper(u UnusedUnexported) { _ = u }
func (s *Service) Method(u UnusedMethod) { _ = u }
func (s *Service) Execute(id string) error { return s.repo.Save(id) }
func (s *Service) ExecuteNoop() {}
`,
		"usecase/save/save_test.go": `package save
type TestOnlyPort interface { Check() }
type TestHolder struct { p TestOnlyPort }
`,
		"usecase/savetest/savetest.go": `package savetest
type SupportPort interface { Support() }
type SupportHolder struct { p SupportPort }
`,
		"adapter/db/db.go": `package db
import (
	"fixture/port/store"
	"fixture/usecase/save"
)
type RepoAlias = store.Repo
type IntAlias = int
type Impl struct{}
func (Impl) Save(string) error { return nil }
type PtrImpl struct{}
func (*PtrImpl) Save(string) error { return nil }
type Generic[T any] struct{}
func (Generic[T]) Save(string) error { return nil }
type Driver struct {
	svc *save.Service
	fn  func(string) error
}
func (d *Driver) Handle(id string) error {
	var _ RepoAlias
	var _ save.Notifier
	_ = d.fn
	return d.svc.Execute(id)
}
`,
		"adapter/db/db_test.go": `package db
import "fixture/port/store"
var _ store.Repo
`,
		"adapter/alias_only/alias_only.go": `package alias_only
import "fixture/port/store"
const marker = 1
type LocalAlias = store.ConcreteImpl
type LocalIface interface { Save(string) error }
type GenericOnly[T any] struct{}
func (GenericOnly[T]) Save(string) error { return nil }
`,
		"adapter/port_only/port_only.go": `package port_only
import "fixture/usecase/save"
var _ save.Notifier
`,
		"adapter/z_driven/z_driven.go": `package z_driven
type ZImpl struct{}
func (*ZImpl) Save(string) error { return nil }
`,
		"adapter/a_driving/a_driving.go": `package a_driving
import "fixture/usecase/save"
var _ *save.Service
`,
	})

	pkgs := LoadFixture(t, dir)
	declared := ListDeclaredPortInterfaces(pkgs, "fixture")
	if len(declared) != 1 || declared[0].Name != "fixture/port/store.Repo" {
		t.Fatalf("ListDeclaredPortInterfaces = %+v, want only fixture/port/store.Repo", declared)
	}

	allPorts := ListPortInterfaces(pkgs, "fixture")
	wantPorts := map[string]bool{
		"fixture/port/store.Repo":             true,
		"fixture/usecase/save.Notifier":       true,
		"fixture/usecase/save.StructOnlyPort": true,
	}
	if len(allPorts) != len(wantPorts) {
		t.Fatalf("ListPortInterfaces = %+v, want %d ports", allPorts, len(wantPorts))
	}
	for _, p := range allPorts {
		if !wantPorts[p.Name] {
			t.Errorf("unexpected port %q in ListPortInterfaces", p.Name)
		}
	}

	byPath := map[string]*packages.Package{}
	for _, pkg := range pkgs {
		byPath[pkg.PkgPath] = pkg
	}

	dbPkg := byPath["fixture/adapter/db"]
	if dbPkg == nil {
		t.Fatal("fixture/adapter/db not found in loaded packages")
	}
	if !IsDrivingAdapter(dbPkg, "fixture") {
		t.Error("IsDrivingAdapter(adapter/db) = false, want true")
	}
	impl := GetImplementation(dbPkg, declared)
	if impl.Name == "" || !strings.Contains(impl.Name, "implements fixture/port/store.Repo") {
		t.Errorf("GetImplementation = %+v, want finding", impl)
	}

	// Alias-only, interface-only, generic-only package must not report an implementation.
	if got := GetImplementation(byPath["fixture/adapter/alias_only"], declared); got != (Finding{}) {
		t.Errorf("GetImplementation(alias_only) = %+v, want empty", got)
	}

	// Pointer-receiver-only implementation.
	if got := GetImplementation(byPath["fixture/adapter/z_driven"], declared); !strings.Contains(got.Name, "ZImpl implements fixture/port/store.Repo") {
		t.Errorf("GetImplementation(z_driven) = %+v, want ZImpl finding", got)
	}

	// ListReferences must exclude _test.go and handle nil from resolve.
	refs := ListReferences(dbPkg, func(obj types.Object) bool {
		return IsPortType(obj, allPorts)
	}, GetDeclaredObject)
	if len(refs) != 3 {
		t.Errorf("ListReferences = %+v, want exactly 3 non-test port references", refs)
	}
	nilRefs := ListReferences(dbPkg, func(obj types.Object) bool {
		return true
	}, func(types.Object) types.Object { return nil })
	if len(nilRefs) != 0 {
		t.Errorf("ListReferences with nil resolver = %+v, want empty", nilRefs)
	}

	// IsPortType on universe error (Pkg() == nil) and non-TypeName object.
	if IsPortType(types.Universe.Lookup("error"), allPorts) {
		t.Error("IsPortType(error) = true, want false")
	}
	if IsPortType(types.NewVar(0, nil, "x", types.Typ[types.Int]), allPorts) {
		t.Error("IsPortType(var) = true, want false")
	}

	// GetDeclaredObject on non-alias, alias to non-named, and non-TypeName.
	intAliasObj := dbPkg.Types.Scope().Lookup("IntAlias")
	if got := GetDeclaredObject(intAliasObj); got != intAliasObj {
		t.Errorf("GetDeclaredObject(IntAlias) = %v, want %v", got, intAliasObj)
	}
	implObj := dbPkg.Types.Scope().Lookup("Impl")
	if got := GetDeclaredObject(implObj); got != implObj {
		t.Errorf("GetDeclaredObject(Impl) = %v, want %v", got, implObj)
	}
	varObj := types.NewVar(0, nil, "v", types.Typ[types.Int])
	if got := GetDeclaredObject(varObj); got != varObj {
		t.Errorf("GetDeclaredObject(var) = %v, want %v", got, varObj)
	}

	// getPortInterface direct checks.
	if name, iface := getPortInterface(types.Typ[types.Int], "fixture"); name != "" || iface != nil {
		t.Errorf("getPortInterface(int) = (%q, %v), want empty", name, iface)
	}
	if name, iface := getPortInterface(types.Universe.Lookup("error").Type(), "fixture"); name != "" || iface != nil {
		t.Errorf("getPortInterface(error) = (%q, %v), want empty", name, iface)
	}
	domainPkg := byPath["fixture/domain/model"]
	if name, iface := getPortInterface(domainPkg.Types.Scope().Lookup("DomainPort").Type(), "fixture"); name != "" || iface != nil {
		t.Errorf("getPortInterface(domain port) = (%q, %v), want empty", name, iface)
	}
	storePkg := byPath["fixture/port/store"]
	if name, iface := getPortInterface(storePkg.Types.Scope().Lookup("Repo").Type(), "fixture"); name != "fixture/port/store.Repo" || iface == nil {
		t.Errorf("getPortInterface(store.Repo) = (%q, %v), want store.Repo", name, iface)
	}
	savePkg := byPath["fixture/usecase/save"]
	if name, iface := getPortInterface(savePkg.Types.Scope().Lookup("Service").Type(), "fixture"); name != "" || iface != nil {
		t.Errorf("getPortInterface(save.Service) = (%q, %v), want empty", name, iface)
	}
	if name, iface := getPortInterface(savePkg.Types.Scope().Lookup("EmptyUseCaseIface").Type(), "fixture"); name != "" || iface != nil {
		t.Errorf("getPortInterface(EmptyUseCaseIface) = (%q, %v), want empty", name, iface)
	}
	if name, iface := getPortInterface(savePkg.Types.Scope().Lookup("ConstraintUseCaseIface").Type(), "fixture"); name != "" || iface != nil {
		t.Errorf("getPortInterface(ConstraintUseCaseIface) = (%q, %v), want empty", name, iface)
	}

	// ListAdapterRoles: port-only reference is not driving, and roles are sorted by PkgPath.
	roles := ListAdapterRoles(
		[]*packages.Package{
			byPath["fixture/adapter/z_driven"],
			byPath["fixture/adapter/port_only"],
			byPath["fixture/adapter/a_driving"],
		},
		pkgs,
		"fixture",
	)
	if len(roles) != 3 {
		t.Fatalf("ListAdapterRoles len = %d, want 3", len(roles))
	}
	if roles[0].PkgPath != "fixture/adapter/a_driving" || roles[1].PkgPath != "fixture/adapter/port_only" || roles[2].PkgPath != "fixture/adapter/z_driven" {
		t.Errorf("ListAdapterRoles order = [%s, %s, %s], want sorted", roles[0].PkgPath, roles[1].PkgPath, roles[2].PkgPath)
	}
	if !roles[0].IsDriving() || roles[0].IsDriven() {
		t.Errorf("a_driving role = %+v, want driving only", roles[0])
	}
	if roles[1].IsDriving() || roles[1].IsDriven() {
		t.Errorf("port_only role = %+v, want neither driving nor driven", roles[1])
	}
	if roles[2].IsDriving() || !roles[2].IsDriven() {
		t.Errorf("z_driven role = %+v, want driven only", roles[2])
	}

	// listUseCaseDependencyFields on unknown decl returns nil.
	if got := listUseCaseDependencyFields(&ast.BadDecl{}); got != nil {
		t.Errorf("listUseCaseDependencyFields(BadDecl) = %v, want nil", got)
	}

	// GetElementType unwraps pointer, slice, array, map, chan.
	base := types.Typ[types.Int]
	wrapped := types.NewPointer(types.NewSlice(types.NewArray(types.NewMap(base, types.NewChan(types.SendRecv, base)), 2)))
	if got := GetElementType(wrapped); got != base {
		t.Errorf("GetElementType = %v, want int", got)
	}
}
