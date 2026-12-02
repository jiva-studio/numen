package load

import (
	"go/types"
	"strings"
	"testing"
)

func TestAdapterRoleHelpersOnTypedFixture(t *testing.T) {
	dir := WriteTreeFixture(t, map[string]string{
		"port/store/store.go": `package store
type Repo interface { Save(id string) error }
type Empty interface{}
type Constraint interface{ ~int | ~string }
type Alias = Repo
`,
		"usecase/save/save.go": `package save
import "fixture/port/store"
type Notifier interface { Notify() }
type Unused interface { Ping() }
type Service struct {
	repo     store.Repo
	notifier *Notifier
	items    []Notifier
}
func New(r store.Repo, n Notifier) *Service { return &Service{repo: r, notifier: &n} }
func (s *Service) Execute(id string) error { return s.repo.Save(id) }
func (s *Service) ExecuteNoop() {}
`,
		"adapter/db/db.go": `package db
import (
	"fixture/port/store"
	"fixture/usecase/save"
)
type RepoAlias = store.Repo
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
	})

	pkgs := LoadFixture(t, dir)
	declared := ListDeclaredPortInterfaces(pkgs, "fixture")
	if len(declared) != 1 || declared[0].Name != "fixture/port/store.Repo" {
		t.Fatalf("ListDeclaredPortInterfaces = %+v, want only fixture/port/store.Repo", declared)
	}

	allPorts := ListPortInterfaces(pkgs, "fixture")
	if len(allPorts) != 2 {
		t.Fatalf("ListPortInterfaces = %+v, want 2 ports (store.Repo and save.Notifier)", allPorts)
	}

	var dbPkg *types.Package
	for _, pkg := range pkgs {
		if pkg.PkgPath == "fixture/adapter/db" {
			dbPkg = pkg.Types
			if !IsDrivingAdapter(pkg, "fixture") {
				t.Error("IsDrivingAdapter(adapter/db) = false, want true")
			}
			impl := GetImplementation(pkg, declared)
			if impl.Name == "" || !strings.Contains(impl.Name, "implements fixture/port/store.Repo") {
				t.Errorf("GetImplementation = %+v, want finding", impl)
			}
			refs := ListReferences(pkg, func(obj types.Object) bool {
				return IsPortType(obj, allPorts)
			}, GetDeclaredObject)
			if len(refs) < 2 {
				t.Errorf("ListReferences = %+v, want at least 2 port references", refs)
			}
			sigs := ListExecuteSignatures(pkg, "fixture")
			if len(sigs) != 1 {
				t.Errorf("ListExecuteSignatures = %d, want 1 (excluding zero-param ExecuteNoop)", len(sigs))
			}
			driverObj, ok := pkg.Types.Scope().Lookup("Driver").Type().Underlying().(*types.Struct)
			if !ok {
				t.Fatal("Driver is not a struct")
			}
			if !IsUseCaseFieldType(driverObj.Field(0).Type(), "fixture") {
				t.Error("IsUseCaseFieldType(*save.Service) = false, want true")
			}
			if IsUseCaseFieldType(driverObj.Field(1).Type(), "fixture") {
				t.Error("IsUseCaseFieldType(func) = true, want false")
			}
			if !IsExecuteFunctionField(driverObj.Field(1), sigs) {
				t.Error("IsExecuteFunctionField(fn) = false, want true")
			}
			if IsExecuteFunctionField(driverObj.Field(0), sigs) {
				t.Error("IsExecuteFunctionField(svc) = true, want false")
			}
			uses := GetFunctionUses(pkg, "fixture")
			if len(uses) == 0 {
				t.Error("GetFunctionUses returned empty map")
			}
		} else if IsDrivingAdapter(pkg, "fixture") {
			t.Errorf("IsDrivingAdapter(%s) = true, want false", pkg.PkgPath)
		}
	}
	if dbPkg == nil {
		t.Fatal("fixture/adapter/db not found in loaded packages")
	}

	// GetElementType unwraps pointer, slice, array, map, chan.
	base := types.Typ[types.Int]
	wrapped := types.NewPointer(types.NewSlice(types.NewArray(types.NewMap(base, types.NewChan(types.SendRecv, base)), 2)))
	if got := GetElementType(wrapped); got != base {
		t.Errorf("GetElementType = %v, want int", got)
	}
}
