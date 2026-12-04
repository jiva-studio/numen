package load

import (
	"go/types"
	"strings"
	"testing"

	"golang.org/x/tools/go/packages"
)

func TestDrivingOneUseCaseOnTypedFixture(t *testing.T) {
	dir := WriteTreeFixture(t, map[string]string{
		"domain/thing/thing.go": `package thing
type Thing struct{}
func (Thing) Execute(int) error { return nil }
`,
		"usecase/alpha/alpha.go": `package alpha
type ExecIface interface { Execute(int) }
type Service struct{}
func New() *Service { return &Service{} }
func (s *Service) Execute(n int) error { return nil }
func (s *Service) ExecuteParamOnly(n int) {}
func (s *Service) ExecuteResultOnly() error { return nil }
func (s *Service) ExecuteNoop() {}
func (s *Service) Other(n int) error { return nil }
var Sentinel = 1
`,
		"usecase/beta/beta.go": `package beta
type Service struct{}
func New() *Service { return &Service{} }
func (s *Service) Execute(id string) error { return nil }
`,
		"adapter/pure/pure.go": `package pure
import "fixture/domain/thing"
type Pure struct { t thing.Thing }
func (p *Pure) Run() error { return p.t.Execute(1) }
`,
		"internal/adapter/bus/bus.go": `package bus
import "fixture/usecase/alpha"
type Bus struct { a *alpha.Service }
func (b *Bus) Send() error { return b.a.Execute(1) }
`,
		"adapter/handler/handler.go": `package handler
import (
	"fixture/domain/thing"
	"fixture/usecase/alpha"
	"fixture/usecase/beta"
)

type LocalExecIface interface { Execute(int) error }
type LocalOtherIface interface { Ping() }

type Handler struct {
	a     *alpha.Service
	b     *beta.Service
	fn    func(int) error
	other int
	execI LocalExecIface
	pingI LocalOtherIface
	dom   thing.Thing
}

func (h *Handler) helperA() error { return h.a.Execute(1) }
func helperB(h *Handler) error    { return h.b.Execute("x") }
func pureHelper()                 {}

// Reaches two use cases via method selector callee and bare ident callee.
func (h *Handler) CallsTwoViaHelpers() {
	_ = h.helperA()
	_ = helperB(h)
}

// Delegates to CallsTwoViaHelpers: must not be reported.
func (h *Handler) DelegatesToJoiner() {
	h.CallsTwoViaHelpers()
}

// Builds a closure calling helperB; only a is reached directly when BuildCallback runs.
func (h *Handler) BuildCallback() func() {
	_ = h.a.Execute(1)
	return func() {
		_ = helperB(h)
	}
}

// Mutual recursion cycle: GetReach must terminate.
func (h *Handler) CycleA() {
	h.CycleB()
	_ = h.a.Execute(1)
}
func (h *Handler) CycleB() {
	h.CycleA()
}

// Self-recursive function reaching two use cases: must still be reported.
func (h *Handler) SelfRecursiveTwo(n int) {
	if n > 0 {
		h.SelfRecursiveTwo(n - 1)
	}
	_ = h.a.Execute(1)
	_ = h.b.Execute("x")
}

// Uses Execute method values on non-field receivers, plus non-Execute and domain Execute.
func DirectExecuteValues() {
	_ = alpha.New().Execute(1)
	_ = beta.New().Execute("x")
	_ = alpha.New().Other(1)
	_ = (thing.Thing{}).Execute(1)
}

// Uses function field matching Execute signature, and method value selector.
func (h *Handler) UsesFnField() error {
	_ = h.pureMethod
	return h.fn(1)
}

func (h *Handler) pureMethod() {}
`,
	})

	pkgs := LoadFixture(t, dir)
	byPath := map[string]*packages.Package{}
	for _, pkg := range pkgs {
		byPath[pkg.PkgPath] = pkg
	}

	// IsDrivingAdapter: adapter/pure (no usecase import) = false, internal/adapter/bus = true, domain = false.
	if IsDrivingAdapter(byPath["fixture/adapter/pure"], "fixture") {
		t.Error("IsDrivingAdapter(adapter/pure) = true, want false")
	}
	if !IsDrivingAdapter(byPath["fixture/internal/adapter/bus"], "fixture") {
		t.Error("IsDrivingAdapter(internal/adapter/bus) = false, want true")
	}
	if IsDrivingAdapter(byPath["fixture/domain/thing"], "fixture") {
		t.Error("IsDrivingAdapter(domain/thing) = true, want false")
	}

	handlerPkg := byPath["fixture/adapter/handler"]
	sigs := ListExecuteSignatures(handlerPkg, "fixture")
	// alpha: Execute(int) error, ExecuteParamOnly(int), ExecuteResultOnly() error (3)
	// beta: Execute(string) error (1)
	// ExecuteNoop, Other, ExecIface are excluded.
	if len(sigs) != 4 {
		t.Errorf("ListExecuteSignatures = %d, want 4", len(sigs))
	}

	// ListExecuteSignatures ignores imported packages with nil Types.
	fakePkg := &packages.Package{
		PkgPath: "fixture/adapter/fake",
		Imports: map[string]*packages.Package{
			"fixture/usecase/niltypes": {PkgPath: "fixture/usecase/niltypes", Types: nil},
		},
	}
	if got := ListExecuteSignatures(fakePkg, "fixture"); len(got) != 0 {
		t.Errorf("ListExecuteSignatures with nil Types = %d, want 0", len(got))
	}

	handlerStruct, ok := handlerPkg.Types.Scope().Lookup("Handler").Type().Underlying().(*types.Struct)
	if !ok {
		t.Fatal("Handler is not a struct")
	}
	// Field indices: 0=a, 1=b, 2=fn, 3=other, 4=execI, 5=pingI, 6=dom
	if !IsUseCaseFieldType(handlerStruct.Field(0).Type(), "fixture") {
		t.Error("IsUseCaseFieldType(*alpha.Service) = false, want true")
	}
	if !IsUseCaseFieldType(handlerStruct.Field(4).Type(), "fixture") {
		t.Error("IsUseCaseFieldType(LocalExecIface) = false, want true")
	}
	if IsUseCaseFieldType(handlerStruct.Field(5).Type(), "fixture") {
		t.Error("IsUseCaseFieldType(LocalOtherIface) = true, want false")
	}
	if IsUseCaseFieldType(handlerStruct.Field(6).Type(), "fixture") {
		t.Error("IsUseCaseFieldType(thing.Thing) = true, want false")
	}
	if IsUseCaseFieldType(types.Universe.Lookup("error").Type(), "fixture") {
		t.Error("IsUseCaseFieldType(error) = true, want false")
	}
	if !IsExecuteFunctionField(handlerStruct.Field(2), sigs) {
		t.Error("IsExecuteFunctionField(fn) = false, want true")
	}
	if IsExecuteFunctionField(handlerStruct.Field(3), sigs) {
		t.Error("IsExecuteFunctionField(other int) = true, want false")
	}

	// ListManyUseCaseCalls across all packages (including non-driving packages).
	findings, functions := ListManyUseCaseCalls(pkgs, "fixture")
	// Reaching functions:
	// bus: Send (1)
	// handler: helperA, helperB, CallsTwoViaHelpers, DelegatesToJoiner, BuildCallback,
	//          CycleA, CycleB, SelfRecursiveTwo, DirectExecuteValues, UsesFnField (10)
	// Total = 11 (excludes pureHelper, pureMethod, forwardDecl, and non-driving packages).
	if functions != 11 {
		t.Errorf("ListManyUseCaseCalls functions = %d, want 11", functions)
	}
	gotNames := make([]string, len(findings))
	for i, f := range findings {
		gotNames[i] = f.Name
	}
	joined := strings.Join(gotNames, "\n")
	if len(findings) != 3 {
		t.Fatalf("ListManyUseCaseCalls findings (%d) =\n%s\nwant 3 (CallsTwoViaHelpers, SelfRecursiveTwo, DirectExecuteValues)", len(findings), joined)
	}
	for _, want := range []string{
		"CallsTwoViaHelpers calls a, b",
		"SelfRecursiveTwo calls a, b",
		"DirectExecuteValues calls alpha.Service.Execute, beta.Service.Execute",
	} {
		if !strings.Contains(joined, want) {
			t.Errorf("missing finding %q in:\n%s", want, joined)
		}
	}

	// getReachName on a package-level function (no receiver).
	topFn := handlerPkg.Types.Scope().Lookup("pureHelper")
	if got := getReachName(topFn); got != "pureHelper" {
		t.Errorf("getReachName(pureHelper) = %q, want pureHelper", got)
	}
}
