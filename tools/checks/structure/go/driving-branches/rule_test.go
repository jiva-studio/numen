package drivingbranches

import (
	"slices"
	"testing"

	"github.com/jiva-studio/numen/tools/checks/structure/go/load"
)

func newFixtureScope() load.BranchScope {
	return load.NewBranchScope("fixture", "fixture/plugins/", "fixture")
}

func TestBranchScope_ReadsTheDrivingPaths(t *testing.T) {
	scope := newFixtureScope()
	for path, want := range map[string]bool{
		"fixture/adapter/window/editor":                      true,
		"fixture/adapter/window":                             true,
		"fixture/adapter/plugin/hostvault":                   true,
		"fixture/adapter/plugin/hostvault/inner":             true,
		"fixture/adapter/plugin/bridge":                      false,
		"fixture/internal/adapterlib/wire":                   true,
		"fixture/internal/adapterlib/wire/wiretest":          true,
		"fixture/internal/adapterlib/other":                  false,
		"fixture/adapter/settings":                           false,
		"fixture/usecase/find":                               false,
		"fixture/plugins/sample/backend/service":             false,
		"fixture/plugins/sample/backend/service/inner":       false,
		"fixture/plugins/sample/backend/wire/vaultwire":      true,
		"fixture/plugins/sample/backend/internal/adapter/db": false,
		"fixture/plugins/sample/backend/usecase/find":        false,
		"fixture/plugins/sample/backend/servicetools":        false,
		"fixture/plugins/sample/frontend/service":            false,
		"other/adapter/window/editor":                        false,
	} {
		if got := scope.HasPackage(path); got != want {
			t.Errorf("%s: in the scope is %v, want %v", path, got, want)
		}
	}
}

func getFixtureTree() map[string]string {
	return map[string]string{
		"domain/vault/vault.go": `package vault

type Span struct{ Start int }

type Vault struct {
	Name string
	Open bool
}
`,
		"usecase/list/list.go": `package list

import (
	"context"
	"errors"

	"fixture/domain/vault"
)

var ErrBusy = errors.New("busy")

type Result struct{ Vaults []vault.Vault }

type List struct{}

func (List) Execute(ctx context.Context) (Result, error) { return Result{}, nil }

type Close struct{}

func (Close) Execute(ctx context.Context, v vault.Vault) error { return nil }
`,
		"adapter/window/vaults/vaults.go": `package vaults

import (
	"context"
	"errors"
	"log/slog"
	"math"
	"net/http"

	"fixture/adapter/driven/arrange"
	"fixture/domain/vault"
	"fixture/gen/wire"
	"fixture/usecase/list"
)

type tally struct{}

func (tally) Count(n int) int { return n }

type Out struct {
	Names []string
	Open  int
}

type Handler struct {
	list    list.List
	close   list.Close
	arrange arrange.Arranger
	tally   tally
	cache   map[string]bool
	log     *slog.Logger
}

func (h *Handler) ClosingLoop(ctx context.Context) error {
	res, err := h.list.Execute(ctx)
	if err != nil {
		return err
	}
	for _, v := range res.Vaults {
		if v.Open {
			if err := h.close.Execute(ctx, v); err != nil {
				return err
			}
		}
	}
	return nil
}

func (h *Handler) Remember(ctx context.Context) error {
	res, err := h.list.Execute(ctx)
	if err != nil {
		return err
	}
	for _, v := range res.Vaults {
		if v.Open {
			h.cache[v.Name] = true
		}
	}
	return nil
}

func (h *Handler) Route(ctx context.Context) error {
	res, err := h.list.Execute(ctx)
	if err != nil {
		return err
	}
	switch res.Vaults[0].Name {
	case "a":
		return h.close.Execute(ctx, res.Vaults[0])
	}
	return nil
}

func (h *Handler) Place(ctx context.Context, vaults []vault.Vault) error {
	for _, v := range vaults {
		if err := h.arrange.Place(ctx, v); err != nil {
			return err
		}
	}
	return nil
}

func (h *Handler) Describe(ctx context.Context) (Out, error) {
	var out Out
	res, err := h.list.Execute(ctx)
	if err != nil {
		return out, err
	}
	for _, v := range res.Vaults {
		if v.Open {
			out.Open++
		}
		out.Names = append(out.Names, h.getName(v))
	}
	return out, nil
}

func (h *Handler) getName(v vault.Vault) string { return v.Name }

func getCode(err error) int {
	switch {
	case errors.Is(err, list.ErrBusy):
		return 2
	case err != nil:
		return 1
	}
	return 0
}

func convertState(v vault.Vault) string {
	switch {
	case v.Open:
		return "open"
	}
	return "closed"
}

func convertAll(vaults []vault.Vault) []string {
	var names []string
	for _, v := range vaults {
		if v.Open {
			names = append(names, v.Name)
		}
	}
	return names
}

func (h *Handler) Pick(ctx context.Context, title string) error {
	if title == "" {
		_, err := h.list.Execute(ctx)
		return err
	}
	return h.close.Execute(ctx, vault.Vault{Name: title})
}

func (h *Handler) Both(ctx context.Context) error {
	if err := h.arrange.Place(ctx, vault.Vault{}); err != nil {
		return err
	}
	_, err := h.list.Execute(ctx)
	return err
}

func (h *Handler) Twice(ctx context.Context) error {
	_, _ = h.list.Execute(ctx)
	_, err := h.list.Execute(ctx)
	return err
}

func (h *Handler) Counted(ctx context.Context) int {
	res, _ := h.list.Execute(ctx)
	return h.tally.Count(len(res.Vaults))
}

func (h *Handler) Provided(ctx context.Context) error {
	return h.close.Execute(ctx, h.arrange.Current())
}

func (h *Handler) Hand(ctx context.Context) error {
	res, _ := h.list.Execute(ctx)
	return h.arrange.Place(ctx, res.Vaults[0])
}

func (h *Handler) Mapped(req *wire.Request) []string {
	var names []string
	for _, one := range req.GetItems() {
		names = append(names, one.GetName())
	}
	return names
}

func (h *Handler) Absent(ctx context.Context) {
	if h.arrange.Pointer() == nil {
		_ = h.close.Execute(ctx, vault.Vault{})
	}
}

func (h *Handler) Serve(w http.ResponseWriter, r *http.Request) {
	if h.arrange.Allows(r.URL.Path) {
		_ = h.close.Execute(r.Context(), vault.Vault{})
	}
}

func (h *Handler) ServeVault(ctx context.Context, v vault.Vault) {
	if h.arrange.Allows(v.Name) {
		_ = h.close.Execute(ctx, vault.Vault{})
	}
}

func (h *Handler) Lease(ctx context.Context) error {
	if h.arrange.Acquire() {
		defer h.arrange.Release()
	}
	_, err := h.list.Execute(ctx)
	return err
}

func (h *Handler) LeaseAndClose(ctx context.Context) error {
	if h.arrange.Acquire() {
		defer h.arrange.Release()
		_ = h.close.Execute(ctx, vault.Vault{})
	}
	return nil
}

func (h *Handler) MapRows(vaults []vault.Vault) []string {
	out := make([]string, len(vaults))
	for i, v := range vaults {
		if v.Open {
			out[i] = "open"
			continue
		}
		out[i] = v.Name
	}
	return out
}

func (h *Handler) Reroute(w http.ResponseWriter, r *http.Request) {
	r = r.WithContext(context.WithValue(r.Context(), "key", h.arrange.Current()))
	if h.arrange.Allows(r.URL.Path) {
		_ = h.close.Execute(r.Context(), vault.Vault{})
	}
}

func narrow(spans []vault.Span) []int32 {
	var out []int32
	for _, s := range spans {
		if s.Start < math.MinInt32 || s.Start > math.MaxInt32 {
			continue
		}
		out = append(out, int32(s.Start))
	}
	return out
}

func (h *Handler) ListNames(vaults []vault.Vault) []string {
	var out []string
	for _, v := range vaults {
		out = append(out, h.arrange.Label(v))
	}
	return out
}

func (h *Handler) Visible(vaults []vault.Vault) []vault.Vault {
	var out []vault.Vault
	for _, v := range vaults {
		if !h.arrange.Allows(v.Name) {
			continue
		}
		out = append(out, v)
	}
	return out
}

func (h *Handler) Delegates(ctx context.Context) error { return h.Both(ctx) }

func (h *Handler) Logs(ctx context.Context) error {
	h.log.Info("listing")
	_, err := h.list.Execute(ctx)
	return err
}
`,
		"adapter/driven/arrange/arrange.go": `package arrange

import (
	"context"

	"fixture/domain/vault"
)

type Arranger struct{}

func (Arranger) Place(ctx context.Context, v vault.Vault) error { return nil }

func (Arranger) Current() vault.Vault { return vault.Vault{} }

func (Arranger) Pointer() *vault.Vault { return nil }

func (Arranger) Acquire() bool { return true }

func (Arranger) Release() {}

func (Arranger) Allows(name string) bool { return name != "" }

func (Arranger) Label(v vault.Vault) string { return v.Name }
`,
		"gen/wire/wire.go": `package wire

type Item struct{}

func (*Item) ProtoReflect() {}

func (*Item) GetName() string { return "" }

type Request struct{}

func (*Request) ProtoReflect() {}

func (*Request) GetItems() []*Item { return nil }
`,
		"adapter/other/other.go": `package other

import (
	"context"

	"fixture/usecase/list"
)

type Handler struct {
	list  list.List
	close list.Close
}

func (h *Handler) ClosingLoop(ctx context.Context) error {
	res, err := h.list.Execute(ctx)
	if err != nil {
		return err
	}
	for _, v := range res.Vaults {
		if err := h.close.Execute(ctx, v); err != nil {
			return err
		}
	}
	return nil
}
`,
		"plugins/sample/backend/domain/card/card.go": "package card\n\ntype Card struct{ Done bool }\n",
		"plugins/sample/backend/service/service.go": `package service

import (
	"context"

	"fixture/plugins/sample/backend/domain/card"
)

type Store interface {
	Save(ctx context.Context, c card.Card) error
}

type Service struct{ store Store }

func (s *Service) Finish(ctx context.Context, cards []card.Card) error {
	for _, c := range cards {
		if c.Done {
			if err := s.store.Save(ctx, c); err != nil {
				return err
			}
		}
	}
	return nil
}

func convertDone(cards []card.Card) int {
	done := 0
	for _, c := range cards {
		if c.Done {
			done++
		}
	}
	return done
}
`,
		"plugins/sample/backend/wire/cardwire/cardwire.go": `package cardwire

import (
	"context"

	"fixture/plugins/sample/backend/domain/card"
)

type Store interface {
	Save(ctx context.Context, c card.Card) error
}

type Service struct{ store Store }

func (s *Service) Finish(ctx context.Context, cards []card.Card) error {
	for _, c := range cards {
		if c.Done {
			if err := s.store.Save(ctx, c); err != nil {
				return err
			}
		}
	}
	return nil
}

func convertDone(cards []card.Card) int {
	done := 0
	for _, c := range cards {
		if c.Done {
			done++
		}
	}
	return done
}
`,
	}
}

func TestBranchRule_RejectsABranchOverDomainDataThatActs(t *testing.T) {
	pkgs := load.LoadFixture(t, load.WriteTreeFixture(t, getFixtureTree()))
	found, functions := load.ListBranchesOverData(pkgs, newFixtureScope())
	want := []string{
		"ClosingLoop if over v.Open",
		"ClosingLoop range over res.Vaults",
		"Finish if over c.Done",
		"Finish range over cards",
		"LeaseAndClose if over h.arrange.Acquire()",
		"Place range over vaults",
		"Remember if over v.Open",
		"Remember range over res.Vaults",
		"Route switch over res.Vaults[0].Name",
		"ServeVault if over h.arrange.Allows(v.Name)",
		"Visible if over !h.arrange.Allows(v.Name)",
	}
	if !slices.Equal(getNames(found), want) {
		t.Errorf("the rule refuses %v, want %v", getNames(found), want)
	}
	if functions != 31 {
		t.Errorf("%d functions read, want 31: the package outside the scope is read or one in it is not", functions)
	}
}

func getActFixtureTree() map[string]string {
	return map[string]string{
		"domain/note/note.go": `package note

type Reader interface{ Read() string }

type Note struct {
	ID    string
	Count int
	Items []string
}
`,
		"usecase/save/save.go": `package save

import (
	"context"

	"fixture/domain/note"
)

type Service struct{}

func (*Service) Execute(ctx context.Context, id string) (note.Note, error) { return note.Note{}, nil }

func (*Service) Act(id string) error { return nil }

func (*Service) Count(id string) int { return 0 }
`,
		"adapter/window/editor/editor.go": `package editor

import (
	"context"

	"fixture/domain/note"
	"fixture/usecase/save"
)

var opened int

type message struct{}

func (*message) ProtoReflect() {}

type Handler struct {
	save    *save.Service
	other   *save.Service
	send    func(context.Context, string) error
	message *message
	count   int
}

func (h *Handler) local() {}

func (h *Handler) Declared(ctx context.Context) {
	n, _ := h.save.Execute(ctx, "a")
	var copied = n
	if copied.Count > 0 {
		h.count++
	}
}

func Global(n note.Note) {
	if n.ID != "" {
		opened = 1
	}
}

func (h *Handler) Else(n note.Note) {
	if n.Count == 2 {
		_ = n
	} else {
		h.count++
	}
}

func (h *Handler) ElseDrop(ids []string, n note.Note) {
	for range ids {
		if n.Count == 3 {
			_ = n
		} else {
			continue
		}
	}
}

func (h *Handler) Go(n note.Note) {
	switch n.ID {
	case "x":
		go h.local()
	}
}

func (h *Handler) Send(n note.Note, out chan int) {
	switch {
	case n.Count == 4:
		out <- 1
	}
}

func (h *Handler) Defer(n note.Note) {
	if n.Count > 1 {
		defer h.local()
		_ = n
	}
}

func (h *Handler) DropCase(notes []note.Note) {
	for _, n := range notes {
		switch n.ID {
		case "":
			continue
		}
	}
}

func (h *Handler) Typed(n note.Note) {
	var value any = n
	switch value.(type) {
	case note.Note:
		_ = h.save.Act("x")
	}
}

func (h *Handler) TypedNamed(ctx context.Context, n note.Note) {
	var value any = n
	switch v := value.(type) {
	case note.Note:
		_ = h.send(ctx, v.ID)
	}
}

func (h *Handler) Collections(byID map[string]*note.Note, queue chan [2]note.Note) {
	if len(byID) > 0 {
		h.count++
	}
	if len(queue) > 0 {
		h.count++
	}
}

func (h *Handler) Message(n note.Note) {
	if n.ID != "" {
		h.message.ProtoReflect()
	}
}

func (h *Handler) Queried(n note.Note) {
	if n.ID != "" {
		_ = h.save.Count(n.ID)
	}
}

func (h *Handler) Compare(reader, other note.Reader) {
	if reader != other {
		h.count++
	}
}

func (h *Handler) Break(ids []string, n note.Note) {
	for range ids {
		if n.Count == 5 {
			break
		}
	}
}

func (h *Handler) Sequenced(ctx context.Context) {
	n, _ := h.save.Execute(ctx, "a")
	var id = n.ID
	_ = h.other.Act(id)
	for _, item := range n.Items {
		_ = h.send(ctx, item)
	}
}
`,
	}
}

// A body acts when it changes state the function does not own, starts a goroutine, defers, sends, or calls a
// collaborator that may fail. A value keeps its origin through a declaration, a conversion to any and a collection.
func TestBranchRule_RejectsEveryKindOfAct(t *testing.T) {
	found, functions := load.ListBranchesOverData(load.LoadFixture(t, load.WriteTreeFixture(t, getActFixtureTree())), newFixtureScope())
	want := []string{
		"Collections if over len(byID) > 0",
		"Collections if over len(queue) > 0",
		"Declared if over copied.Count > 0",
		"Defer if over n.Count > 1",
		"DropCase switch over n.ID",
		"Else if over n.Count == 2",
		"ElseDrop if over n.Count == 3",
		"Global if over n.ID != \"\"",
		"Go switch over n.ID",
		"Send switch over n.Count == 4",
		"Sequenced range over n.Items",
		"Typed switch over value",
		"TypedNamed switch over value",
	}
	if !slices.Equal(getNames(found), want) {
		t.Errorf("the rule refuses %q, want %q", getNames(found), want)
	}
	if functions != 18 {
		t.Errorf("%d functions read, want 18", functions)
	}
}

// An answer reaches the next collaborator through a declaration and through a range as well.
func TestSequenceRule_FollowsAnAnswerThroughADeclarationAndARange(t *testing.T) {
	found, functions := load.ListSequencedCollaborators(load.LoadFixture(t, load.WriteTreeFixture(t, getActFixtureTree())), newFixtureScope())
	if want := []string{"Sequenced sequences other, save, send"}; !slices.Equal(getNames(found), want) {
		t.Errorf("the rule refuses %v, want %v", getNames(found), want)
	}
	if functions != 17 {
		t.Errorf("%d methods read, want 17", functions)
	}
}

func TestSequenceRule_RejectsAMethodCallingTwoHeldCollaborators(t *testing.T) {
	pkgs := load.LoadFixture(t, load.WriteTreeFixture(t, getFixtureTree()))
	found, functions := load.ListSequencedCollaborators(pkgs, newFixtureScope())
	want := []string{
		"ClosingLoop sequences close, list",
		"Hand sequences arrange, list",
		"Route sequences close, list",
	}
	if !slices.Equal(getNames(found), want) {
		t.Errorf("the rule refuses %v, want %v", getNames(found), want)
	}
	if functions != 26 {
		t.Errorf("%d methods read, want 26", functions)
	}
}
