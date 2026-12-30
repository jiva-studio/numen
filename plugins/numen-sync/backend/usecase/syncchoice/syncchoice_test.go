package syncchoice_test

import (
	"context"
	"errors"
	"slices"
	"sync"
	"testing"
	"testing/synctest"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/ports"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/syncchoice"
)

type stubIdentity struct {
	id  session.Identity
	err error
}

func (s stubIdentity) GetPublicIdentity(context.Context) (session.Identity, error) {
	return s.id, s.err
}

func (s stubIdentity) SignAsDevice(context.Context, []byte) ([]byte, error) { return nil, nil }

type stubChoice struct {
	chosen     map[string]bool
	chooseErr  error
	isChosenEr error
	chosenAcct string
}

func (s *stubChoice) IsChosen(_ context.Context, account string) (bool, error) {
	if s.isChosenEr != nil {
		return false, s.isChosenEr
	}
	return s.chosen[account], nil
}

func (s *stubChoice) Choose(_ context.Context, account string) error {
	if s.chooseErr != nil {
		return s.chooseErr
	}
	s.chosenAcct = account
	if s.chosen == nil {
		s.chosen = map[string]bool{}
	}
	s.chosen[account] = true
	return nil
}

func (*stubChoice) IsNewChoice(context.Context, string) (bool, error) { return false, nil }

func (*stubChoice) RecordSignIn(context.Context, string, []byte) error { return nil }

func (s *stubChoice) ForgetDeleted(_ context.Context, account string, _ []byte) error {
	delete(s.chosen, account)
	return nil
}

type stubHost struct {
	ports.Host
	vaults []domain.Vault
	err    error
}

func (s stubHost) GetVaults(context.Context) ([]domain.Vault, error) {
	return s.vaults, s.err
}

type stubLinks struct {
	ports.Links
	errs map[domain.VaultID]error
}

func (s stubLinks) ReadLink(_ context.Context, id domain.VaultID) (vaultlink.Link, error) {
	if err, ok := s.errs[id]; ok {
		return vaultlink.Link{}, err
	}
	return vaultlink.Link{}, nil
}

func TestChoose_RecordsAccountAndWakes(t *testing.T) {
	choice := &stubChoice{}
	woke := false
	uc := syncchoice.NewChoose(syncchoice.Deps{
		Identity: stubIdentity{id: session.Identity{AccountFingerprint: "acct-1"}},
		Choice:   choice,
		Wake:     func() { woke = true },
	})

	if err := uc.Execute(t.Context()); err != nil {
		t.Fatal(err)
	}
	if choice.chosenAcct != "acct-1" {
		t.Errorf("chosen account = %q, want acct-1", choice.chosenAcct)
	}
	if !woke {
		t.Error("expected Wake to be called")
	}
}

func TestChoose_HandlesNilWakeAndErrors(t *testing.T) {
	boom := errors.New("boom")

	if err := syncchoice.NewChoose(syncchoice.Deps{
		Identity: stubIdentity{err: session.ErrNoIdentity},
		Choice:   &stubChoice{},
	}).Execute(t.Context()); !errors.Is(err, session.ErrNoIdentity) {
		t.Fatalf("identity error = %v, want ErrNoIdentity", err)
	}

	woke := false
	if err := syncchoice.NewChoose(syncchoice.Deps{
		Identity: stubIdentity{id: session.Identity{AccountFingerprint: "acct-1"}},
		Choice:   &stubChoice{chooseErr: boom},
		Wake:     func() { woke = true },
	}).Execute(t.Context()); !errors.Is(err, boom) {
		t.Fatalf("choose error = %v, want boom", err)
	}
	if woke {
		t.Error("Wake should not be called when Choose fails")
	}

	choice := &stubChoice{}
	if err := syncchoice.NewChoose(syncchoice.Deps{
		Identity: stubIdentity{id: session.Identity{AccountFingerprint: "acct-2"}},
		Choice:   choice,
	}).Execute(t.Context()); err != nil {
		t.Fatalf("nil Wake returned error: %v", err)
	}
	if choice.chosenAcct != "acct-2" {
		t.Errorf("chosen account = %q, want acct-2", choice.chosenAcct)
	}
}

func TestGetChoice_ChecksIdentityChoiceAndLinkedVaults(t *testing.T) {
	id := stubIdentity{id: session.Identity{AccountFingerprint: "acct-1"}}
	boom := errors.New("boom")

	t.Run("identity error", func(t *testing.T) {
		got, err := syncchoice.NewGetChoice(syncchoice.GetDeps{
			Identity: stubIdentity{err: session.ErrNoIdentity},
			Choice:   &stubChoice{},
		}).Execute(t.Context())
		if got || !errors.Is(err, session.ErrNoIdentity) {
			t.Fatalf("got (%v, %v), want (false, ErrNoIdentity)", got, err)
		}
	})

	t.Run("choice error", func(t *testing.T) {
		got, err := syncchoice.NewGetChoice(syncchoice.GetDeps{
			Identity: id,
			Choice:   &stubChoice{isChosenEr: boom},
		}).Execute(t.Context())
		if got || !errors.Is(err, boom) {
			t.Fatalf("got (%v, %v), want (false, boom)", got, err)
		}
	})

	t.Run("already chosen skips host lookup", func(t *testing.T) {
		got, err := syncchoice.NewGetChoice(syncchoice.GetDeps{
			Identity: id,
			Choice:   &stubChoice{chosen: map[string]bool{"acct-1": true}},
			Host:     stubHost{err: boom},
			Links:    stubLinks{},
		}).Execute(t.Context())
		if !got || err != nil {
			t.Fatalf("got (%v, %v), want (true, nil)", got, err)
		}
	})

	t.Run("nil host or nil links returns false", func(t *testing.T) {
		got, err := syncchoice.NewGetChoice(syncchoice.GetDeps{
			Identity: id,
			Choice:   &stubChoice{},
			Links:    stubLinks{},
		}).Execute(t.Context())
		if got || err != nil {
			t.Fatalf("nil host: got (%v, %v), want (false, nil)", got, err)
		}
		got, err = syncchoice.NewGetChoice(syncchoice.GetDeps{
			Identity: id,
			Choice:   &stubChoice{},
			Host:     stubHost{vaults: []domain.Vault{{ID: "v1"}}},
		}).Execute(t.Context())
		if got || err != nil {
			t.Fatalf("nil links: got (%v, %v), want (false, nil)", got, err)
		}
	})

	t.Run("host get vaults error", func(t *testing.T) {
		got, err := syncchoice.NewGetChoice(syncchoice.GetDeps{
			Identity: id,
			Choice:   &stubChoice{},
			Host:     stubHost{err: boom},
			Links:    stubLinks{},
		}).Execute(t.Context())
		if got || !errors.Is(err, boom) {
			t.Fatalf("got (%v, %v), want (false, boom)", got, err)
		}
	})

	t.Run("linked vault after unconnected and other-server vaults returns true", func(t *testing.T) {
		got, err := syncchoice.NewGetChoice(syncchoice.GetDeps{
			Identity: id,
			Choice:   &stubChoice{},
			Host:     stubHost{vaults: []domain.Vault{{ID: "v1"}, {ID: "v2"}, {ID: "v3"}}},
			Links: stubLinks{errs: map[domain.VaultID]error{
				"v1": vaultlink.ErrNotConnected,
				"v2": vaultlink.ErrOtherServer,
			}},
		}).Execute(t.Context())
		if !got || err != nil {
			t.Fatalf("got (%v, %v), want (true, nil)", got, err)
		}
	})

	t.Run("no linked vaults returns false", func(t *testing.T) {
		got, err := syncchoice.NewGetChoice(syncchoice.GetDeps{
			Identity: id,
			Choice:   &stubChoice{},
			Host:     stubHost{vaults: []domain.Vault{{ID: "v1"}, {ID: "v2"}}},
			Links: stubLinks{errs: map[domain.VaultID]error{
				"v1": vaultlink.ErrNotConnected,
				"v2": vaultlink.ErrOtherServer,
			}},
		}).Execute(t.Context())
		if got || err != nil {
			t.Fatalf("got (%v, %v), want (false, nil)", got, err)
		}
	})

	t.Run("unexpected link read error is returned", func(t *testing.T) {
		got, err := syncchoice.NewGetChoice(syncchoice.GetDeps{
			Identity: id,
			Choice:   &stubChoice{},
			Host:     stubHost{vaults: []domain.Vault{{ID: "v1"}}},
			Links:    stubLinks{errs: map[domain.VaultID]error{"v1": boom}},
		}).Execute(t.Context())
		if got || !errors.Is(err, boom) {
			t.Fatalf("got (%v, %v), want (false, boom)", got, err)
		}
	})
}

func TestChoose_WakesNothingWhenTheChoiceIsMadeAlready(t *testing.T) {
	choice := &stubChoice{chosen: map[string]bool{"acct-1": true}}
	wakes := 0
	uc := syncchoice.NewChoose(syncchoice.Deps{
		Identity: stubIdentity{id: session.Identity{AccountFingerprint: "acct-1"}},
		Choice:   choice,
		Wake:     func() { wakes++ },
	})

	for range 3 {
		if err := uc.Execute(t.Context()); err != nil {
			t.Fatal(err)
		}
	}

	if wakes != 0 {
		t.Errorf("Wake was called %d times for a choice made already, want none", wakes)
	}
	if choice.chosenAcct != "" {
		t.Errorf("the choice was written again for %q, want no write", choice.chosenAcct)
	}
}

func TestChoose_ReturnsTheErrorOfReadingTheChoice(t *testing.T) {
	boom := errors.New("boom")
	woke := false
	err := syncchoice.NewChoose(syncchoice.Deps{
		Identity: stubIdentity{id: session.Identity{AccountFingerprint: "acct-1"}},
		Choice:   &stubChoice{isChosenEr: boom},
		Wake:     func() { woke = true },
	}).Execute(t.Context())

	if !errors.Is(err, boom) || woke {
		t.Errorf("Execute = %v and woke = %v, want boom and no wake", err, woke)
	}
}

type recordedKeeper struct {
	keeps []bool
	err   error
}

func (k *recordedKeeper) Keep(_ context.Context, keep bool) error {
	if k.err != nil {
		return k.err
	}
	k.keeps = append(k.keeps, keep)
	return nil
}

func TestGetChoice_TellsTheKeeperEachAnswerThatChanged(t *testing.T) {
	choice, keeper := &stubChoice{}, &recordedKeeper{}
	identity := stubIdentity{id: session.Identity{AccountFingerprint: "acct-1"}}
	get := syncchoice.NewGetChoice(syncchoice.GetDeps{Identity: identity, Choice: choice, Keeper: keeper})
	choose := syncchoice.NewChoose(syncchoice.Deps{Identity: identity, Choice: choice})

	read := func() {
		t.Helper()
		if _, err := get.Execute(t.Context()); err != nil {
			t.Fatal(err)
		}
	}
	read()
	read()
	if err := choose.Execute(t.Context()); err != nil {
		t.Fatal(err)
	}
	read()
	read()
	if err := choice.ForgetDeleted(t.Context(), "acct-1", []byte("device-1")); err != nil {
		t.Fatal(err)
	}
	read()

	if want := []bool{false, true, false}; !slices.Equal(keeper.keeps, want) {
		t.Errorf("keeps = %v, want %v", keeper.keeps, want)
	}
}

func TestGetChoice_TellsTheKeeperAgainAfterACallThatFailed(t *testing.T) {
	keeper := &recordedKeeper{err: errors.New("host away")}
	var warned []error
	get := syncchoice.NewGetChoice(syncchoice.GetDeps{
		Identity: stubIdentity{id: session.Identity{AccountFingerprint: "acct-1"}}, Choice: &stubChoice{}, Keeper: keeper,
		Warn: func(_ string, err error) { warned = append(warned, err) },
	})

	if _, err := get.Execute(t.Context()); err != nil {
		t.Fatal(err)
	}
	keeper.err = nil
	if _, err := get.Execute(t.Context()); err != nil {
		t.Fatal(err)
	}

	if !slices.Equal(keeper.keeps, []bool{false}) || len(warned) != 1 {
		t.Errorf("keeps = %v, warned = %v, want the answer told once after the failure was warned", keeper.keeps, warned)
	}
}

func TestGetChoice_TellsTheKeeperNothingWithoutAnIdentity(t *testing.T) {
	keeper := &recordedKeeper{}
	get := syncchoice.NewGetChoice(syncchoice.GetDeps{Identity: stubIdentity{err: session.ErrNoIdentity}, Choice: &stubChoice{}, Keeper: keeper})

	if _, err := get.Execute(t.Context()); !errors.Is(err, session.ErrNoIdentity) {
		t.Fatalf("error = %v, want ErrNoIdentity", err)
	}
	if len(keeper.keeps) != 0 {
		t.Errorf("keeps = %v, want none", keeper.keeps)
	}
}

type pausedChoice struct {
	reads   int
	entered chan struct{}
	release chan struct{}
}

func (p *pausedChoice) IsChosen(context.Context, string) (bool, error) {
	p.reads++
	if p.reads > 1 {
		return true, nil
	}
	close(p.entered)
	<-p.release
	return false, nil
}

func (p *pausedChoice) Choose(context.Context, string) error { return nil }

func (*pausedChoice) IsNewChoice(context.Context, string) (bool, error) { return false, nil }

func (*pausedChoice) RecordSignIn(context.Context, string, []byte) error { return nil }

func (p *pausedChoice) ForgetDeleted(context.Context, string, []byte) error { return nil }

func TestGetChoice_TellsTheKeeperNoAnswerOfAReadThatANewerReadOvertook(t *testing.T) {
	choice := &pausedChoice{reads: 0, entered: make(chan struct{}), release: make(chan struct{})}
	keeper := &recordedKeeper{}
	get := syncchoice.NewGetChoice(syncchoice.GetDeps{
		Identity: stubIdentity{id: session.Identity{AccountFingerprint: "acct-1"}}, Choice: choice, Keeper: keeper,
	})
	older := make(chan error, 1)
	go func() {
		_, err := get.Execute(t.Context())
		older <- err
	}()
	<-choice.entered

	if _, err := get.Execute(t.Context()); err != nil {
		t.Fatal(err)
	}
	close(choice.release)
	if err := <-older; err != nil {
		t.Fatal(err)
	}

	if want := []bool{true}; !slices.Equal(keeper.keeps, want) {
		t.Errorf("keeps = %v, want %v: the read made before the choice ended after the one made after it", keeper.keeps, want)
	}
}

type gatedChoice struct {
	mu       sync.Mutex
	isChosen bool
	before   chan struct{}
	after    chan struct{}
}

func (g *gatedChoice) IsChosen(context.Context, string) (bool, error) {
	g.mu.Lock()
	before, after := g.before, g.after
	g.before, g.after = nil, nil
	g.mu.Unlock()
	if before != nil {
		<-before
	}
	isChosen := g.read()
	if after != nil {
		<-after
	}
	return isChosen, nil
}

func (g *gatedChoice) read() bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.isChosen
}

func (g *gatedChoice) set(isChosen bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.isChosen = isChosen
}

func (g *gatedChoice) holdNextRead(before, after chan struct{}) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.before, g.after = before, after
}

func (g *gatedChoice) Choose(context.Context, string) error { g.set(true); return nil }

func (*gatedChoice) IsNewChoice(context.Context, string) (bool, error) { return false, nil }

func (*gatedChoice) RecordSignIn(context.Context, string, []byte) error { return nil }

func (g *gatedChoice) ForgetDeleted(context.Context, string, []byte) error { g.set(false); return nil }

type scriptedKeeper struct {
	keeps  []bool
	answer func(ctx context.Context) error
}

func (k *scriptedKeeper) Keep(ctx context.Context, keep bool) error {
	k.keeps = append(k.keeps, keep)
	answer := k.answer
	k.answer = nil
	if answer == nil {
		return nil
	}
	return answer(ctx)
}

func newGatedGet(choice ports.SyncChoice, keeper ports.ProcessKeeper) *syncchoice.GetChoice {
	return syncchoice.NewGetChoice(syncchoice.GetDeps{
		Identity: stubIdentity{id: session.Identity{AccountFingerprint: "acct-1"}}, Choice: choice, Keeper: keeper,
	})
}

func readChoice(t *testing.T, get *syncchoice.GetChoice) {
	t.Helper()
	if _, err := get.Execute(t.Context()); err != nil {
		t.Error(err)
	}
}

func TestGetChoice_SendsTheKeeperNoAnswerOlderThanTheLast(t *testing.T) {
	for name, isChosen := range map[string]bool{"the choice is made": true, "the choice goes away": false} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				choice, keeper := &gatedChoice{isChosen: !isChosen}, &scriptedKeeper{}
				get := newGatedGet(choice, keeper)
				readChoice(t, get)
				seesNew, seesOld := make(chan struct{}), make(chan struct{})
				choice.holdNextRead(seesNew, nil)
				go readChoice(t, get)
				synctest.Wait()
				choice.holdNextRead(nil, seesOld)
				go readChoice(t, get)
				synctest.Wait()

				choice.set(isChosen)
				close(seesNew)
				synctest.Wait()
				close(seesOld)
				synctest.Wait()
				readChoice(t, get)

				if want := []bool{!isChosen, isChosen}; !slices.Equal(keeper.keeps, want) {
					t.Errorf("keeps = %v, want %v", keeper.keeps, want)
				}
			})
		})
	}
}

func TestGetChoice_SendsTheKeeperAChoiceClearedDuringTheCallBefore(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		choice, keeper := &gatedChoice{}, &scriptedKeeper{}
		get := newGatedGet(choice, keeper)
		readChoice(t, get)
		answered := make(chan struct{})
		keeper.answer = func(context.Context) error { <-answered; return nil }
		choice.set(true)
		go readChoice(t, get)
		synctest.Wait()

		choice.set(false)
		go readChoice(t, get)
		synctest.Wait()
		close(answered)
		synctest.Wait()

		if want := []bool{false, true, false}; !slices.Equal(keeper.keeps, want) {
			t.Errorf("keeps = %v, want %v", keeper.keeps, want)
		}
	})
}

func TestGetChoice_SendsTheKeeperThePreviousAnswerAfterACallThatFailed(t *testing.T) {
	choice, keeper := &gatedChoice{}, &scriptedKeeper{}
	get := newGatedGet(choice, keeper)
	readChoice(t, get)
	keeper.answer = func(context.Context) error { return errors.New("the reply was lost") }
	choice.set(true)
	readChoice(t, get)

	choice.set(false)
	readChoice(t, get)

	if want := []bool{false, true, false}; !slices.Equal(keeper.keeps, want) {
		t.Errorf("keeps = %v, want %v: the host may have taken the call that failed", keeper.keeps, want)
	}
}

func TestGetChoice_SendsTheKeeperTheAnswerAfterACallThatNeverEnds(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		choice, keeper := &gatedChoice{isChosen: true}, &scriptedKeeper{}
		keeper.answer = func(ctx context.Context) error { <-ctx.Done(); return ctx.Err() }
		get := newGatedGet(choice, keeper)

		readChoice(t, get)
		readChoice(t, get)

		if want := []bool{true, true}; !slices.Equal(keeper.keeps, want) {
			t.Errorf("keeps = %v, want %v", keeper.keeps, want)
		}
	})
}

func TestGetChoice_AnswersACanceledReadThatWaitsForTheKeeper(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		choice, keeper := &gatedChoice{isChosen: true}, &scriptedKeeper{}
		answered := make(chan struct{})
		keeper.answer = func(context.Context) error { <-answered; return nil }
		get := newGatedGet(choice, keeper)
		go readChoice(t, get)
		synctest.Wait()
		ctx, cancel := context.WithCancel(t.Context())
		ended := make(chan struct{})
		go func() {
			defer close(ended)
			if isChosen, err := get.Execute(ctx); !isChosen || err != nil {
				t.Errorf("Execute = %v, %v, want the choice that was read", isChosen, err)
			}
		}()
		synctest.Wait()

		cancel()
		<-ended
		close(answered)
		synctest.Wait()

		if want := []bool{true}; !slices.Equal(keeper.keeps, want) {
			t.Errorf("keeps = %v, want %v", keeper.keeps, want)
		}
	})
}
