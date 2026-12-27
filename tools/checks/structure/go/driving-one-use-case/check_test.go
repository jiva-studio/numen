package drivingoneusecase

import (
	"os"
	"slices"
	"testing"

	"github.com/jiva-studio/numen/tools/checks/structure/go/load"
)

func TestDrivingCallRule_RejectsAFunctionCallingTwoUseCases(t *testing.T) {
	dir := load.WriteTreeFixture(t, map[string]string{
		"usecase/find/find.go": "package find\n\ntype Find struct{}\n\nfunc (Find) Execute() {}\n\ntype Save struct{}\n\nfunc (Save) Execute() {}\n",
		"adapter/window/one/one.go": `package one

import "fixture/usecase/find"

type Reader interface{ Execute() }

type Helper struct{ save *find.Save }

func (h *Helper) Write() { h.save.Execute() }

type Handler struct {
	find   find.Find
	save   *find.Save
	reader Reader
	helper *Helper
	other  int
}

func (h *Handler) Both()    { h.find.Execute(); h.save.Execute() }
func (h *Handler) Passed()  { run(h.find.Execute, h.reader.Execute) }
func (h *Handler) Through() { h.find.Execute(); h.helper.Write() }
func (h *Handler) Above()   { h.Through() }
func (h *Handler) Again()   { h.find.Execute(); h.find.Execute() }
func (h *Handler) One()     { h.save.Execute() }
func (h *Handler) None()    { h.other++ }

func (h *Handler) Handed() { hand(h.find, h.save) }

func run(...func()) {}

func hand(...any) {}
`,
	})
	found, functions := load.ListManyUseCaseCalls(load.LoadFixture(t, dir), "fixture")
	want := []string{"one.go:19 Both calls find, save", "one.go:20 Passed calls find, reader", "one.go:21 Through calls find, save", "one.go:27 Handed calls find, save"}
	if !slices.Equal(load.FormatFindings(found), want) {
		t.Errorf("the rule refuses %v, want %v", load.FormatFindings(found), want)
	}
	if functions != 8 {
		t.Errorf("%d functions reach a use case, want 8", functions)
	}
}

// The driving adapters are the packages that import a use case package, not a list of folders; the use cases
// a function reaches count through a field that holds a function of an Execute signature and through an
// Execute method taken as a value, and a callback of another signature is no use case.
func TestDrivingCallRule_CountsUseCasesReachedAsFunctionValues(t *testing.T) {
	dir := load.WriteTreeFixture(t, map[string]string{
		"usecase/note/note.go": `package note

import "context"

type Open struct{}

func (Open) Execute(ctx context.Context, id string) (string, error) { return id, nil }

type Close struct{}

func (Close) Execute(ctx context.Context, id string) error { return nil }
`,
		"adapter/anywhere/deep/deep.go": `package deep

import (
	"context"

	"fixture/usecase/note"
)

type Handler struct {
	open     func(ctx context.Context, id string) (string, error)
	close    func(ctx context.Context, id string) error
	onChange func(id string)
	opening  note.Open
}

func (h *Handler) Function() {
	_, _ = h.open(context.Background(), "a")
	_ = h.close(context.Background(), "a")
}

func (h *Handler) Callback() {
	h.onChange("a")
	_ = h.close(context.Background(), "a")
}

func (h *Handler) Value() {
	var closing note.Close
	run(closing.Execute, h.opening.Execute)
}

func (h *Handler) Method() {
	_ = note.Open.Execute
	_ = note.Close.Execute
}

func (h *Handler) Local() {
	var closing note.Close
	_ = closing.Execute(context.Background(), "a")
	_ = closing.Execute(context.Background(), "b")
}

func run(...any) {}
`,
		"adapter/free/free.go": `package free

import "context"

type Handler struct {
	open  func(ctx context.Context, id string) (string, error)
	close func(ctx context.Context, id string) error
}

func (h *Handler) Both() { _, _ = h.open(context.Background(), ""); _ = h.close(context.Background(), "") }
`,
	})
	found, _ := load.ListManyUseCaseCalls(load.LoadFixture(t, dir), "fixture")
	want := []string{
		"deep.go:16 Function calls close, open",
		"deep.go:26 Value calls note.Close.Execute, opening",
		"deep.go:31 Method calls note.Close.Execute, note.Open.Execute",
	}
	if !slices.Equal(load.FormatFindings(found), want) {
		t.Errorf("the rule refuses %v, want %v", load.FormatFindings(found), want)
	}
}

// A call in a function literal runs when its caller decides, a recursion ends, and what is no Execute method of a
// use case package counts for nothing: an Execute of the domain, another method of a use case, a callback that has
// the signature of an Execute without parameters and results.
func TestDrivingCallRule_FollowsTheCallsThatRunWithTheFunction(t *testing.T) {
	dir := load.WriteTreeFixture(t, map[string]string{
		"domain/thing/thing.go": "package thing\n\ntype Thing struct{}\n\nfunc (Thing) Execute(int) error { return nil }\n",
		"usecase/alpha/alpha.go": `package alpha

type Runner interface{ Execute(string) string }

type Service struct{}

func New() *Service { return &Service{} }

func (*Service) Execute(int) error { return nil }

func (*Service) ExecuteOnly(bool) {}

func (*Service) ExecuteResult() bool { return true }

func (*Service) ExecuteNothing() {}

func (*Service) Other(int) error { return nil }

var Default = 1
`,
		"usecase/beta/beta.go": `package beta

type Service struct{}

func New() *Service { return &Service{} }

func (*Service) Execute(string) error { return nil }
`,
		"internal/adapter/bus/bus.go": `package bus

import (
	"fixture/usecase/alpha"
	"fixture/usecase/beta"
)

type Bus struct {
	a *alpha.Service
	b *beta.Service
}

func (b *Bus) Send() { _ = b.a.Execute(1); _ = b.b.Execute("") }
`,
		"container/container.go": `package container

import (
	"fixture/usecase/alpha"
	"fixture/usecase/beta"
)

func Start() { _ = alpha.New().Execute(1); _ = beta.New().Execute("") }
`,
		"adapter/handler/handler.go": `package handler

import (
	"fixture/domain/thing"
	"fixture/usecase/alpha"
	"fixture/usecase/beta"
)

type Pinger interface{ Ping() }

type Handler struct {
	a        *alpha.Service
	b        *beta.Service
	only     func(bool)
	result   func() bool
	runner   func(string) string
	onChange func()
	ping     Pinger
	thing    thing.Thing
	err      error
}

func (h *Handler) useA() { _ = h.a.Execute(1) }

func useB(h *Handler) { _ = h.b.Execute("") }

func (h *Handler) Joined() { h.useA(); useB(h) }

func (h *Handler) Delegating() { h.Joined() }

func (h *Handler) Building() func() {
	h.useA()
	return func() { useB(h) }
}

func (h *Handler) Recursive(n int) {
	if n > 0 {
		h.Recursive(n - 1)
	}
	h.useA()
	useB(h)
}

func (h *Handler) CycleA() { h.CycleB(); h.useA() }

func (h *Handler) CycleB() { h.CycleA() }

func Constructed() { _ = alpha.New().Execute(1); _ = beta.New().Execute("") }

func (h *Handler) Fields() { h.only(true); _ = h.result() }

func (h *Handler) Others() {
	h.useA()
	_ = h.thing.Execute(1)
	_ = alpha.New().Other(1)
	_ = h.runner("")
	h.ping.Ping()
	_ = h.err.Error()
	h.onChange()
}
`,
	})
	found, functions := load.ListManyUseCaseCalls(load.LoadFixture(t, dir), "fixture")
	want := []string{
		"bus.go:13 Send calls a, b",
		"handler.go:27 Joined calls a, b",
		"handler.go:36 Recursive calls a, b",
		"handler.go:48 Constructed calls alpha.Service.Execute, beta.Service.Execute",
		"handler.go:50 Fields calls only, result",
	}
	if !slices.Equal(load.FormatFindings(found), want) {
		t.Errorf("the rule refuses %v, want %v", load.FormatFindings(found), want)
	}
	if functions != 12 {
		t.Errorf("%d functions reach a use case, want 12", functions)
	}
}

func TestMain(m *testing.M) {
	os.Exit(load.RunTests(m))
}
