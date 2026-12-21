package identity_test

import (
	"errors"
	"maps"
	"testing"

	identitydomain "github.com/jiva-studio/numen/libs/core/kernel/domain/identity"
	identitylib "github.com/jiva-studio/numen/libs/shared/identity"
)

func kitOfRestoredPhone(t *testing.T) (older, current []byte, kit identitydomain.Kit) {
	t.Helper()
	desktop := newRestoreKit(t, "Desktop")
	if _, err := desktop.create.Execute(t.Context(), getLegalWords()); err != nil {
		t.Fatal(err)
	}
	older = desktop.getChain(t)
	phone := newRestoreKit(t, "Phone")
	if err := phone.start.Execute(t.Context(), getLegalWords(), "", true); err != nil {
		t.Fatal(err)
	}
	if err := phone.complete.Execute(t.Context(), syncPlugin, older); err != nil {
		t.Fatal(err)
	}
	return older, phone.getChain(t), phone.kitOf(t, getLegalWords())
}

func TestSaveRecoveryKit_LengthAndHeadOfTheDeviceChain(t *testing.T) {
	t.Parallel()
	_, current, made := kitOfRestoredPhone(t)

	chain, err := identitylib.ParseChain(current)
	if err != nil {
		t.Fatal(err)
	}
	if made.ChainMark != chain.GetMark().String() {
		t.Errorf("kit chain mark = %q, want %q", made.ChainMark, chain.GetMark().String())
	}
}

func TestCompleteRestore_RefusesAChainThatIsOlderThanTheChainMarkOfTheKit(t *testing.T) {
	t.Parallel()
	older, _, made := kitOfRestoredPhone(t)
	fresh := newRestoreKit(t, "Tablet")
	if err := fresh.startKit.Execute(t.Context(), pick(t, made, 1, 2), made.ChainMark, false); err != nil {
		t.Fatal(err)
	}
	before := fresh.keys.snapshot()

	err := fresh.complete.Execute(t.Context(), syncPlugin, older)

	if !errors.Is(err, identitydomain.ErrChainOutdated) {
		t.Fatalf("error = %v, want ErrChainOutdated", err)
	}
	if !maps.Equal(fresh.keys.snapshot(), before) {
		t.Error("the restored identity changed after a refused join")
	}
	if _, err := fresh.get.Execute(t.Context()); err != nil {
		t.Errorf("GetIdentity error = %v, want the restored identity", err)
	}
	if pending, err := fresh.pending.Execute(t.Context()); err != nil || !pending.IsPending {
		t.Errorf("pending = %+v, error = %v, want the join still pending after a refusal", pending, err)
	}
}

func TestCompleteRestore_RefusesNoChainWhenTheKitNamesOne(t *testing.T) {
	t.Parallel()
	_, _, made := kitOfRestoredPhone(t)
	fresh := newRestoreKit(t, "Tablet")
	if err := fresh.start.Execute(t.Context(), getLegalWords(), made.ChainMark, false); err != nil {
		t.Fatal(err)
	}
	before := fresh.keys.snapshot()

	if err := fresh.complete.Execute(t.Context(), syncPlugin, nil); !errors.Is(err, identitydomain.ErrChainOutdated) {
		t.Errorf("error = %v, want ErrChainOutdated", err)
	}
	if !maps.Equal(fresh.keys.snapshot(), before) {
		t.Error("the restored identity changed after a refused join")
	}
}

func TestCompleteRestore_RefusesAChainOfAnotherHistoryThatIsAsLongAsTheMark(t *testing.T) {
	t.Parallel()
	_, _, made := kitOfRestoredPhone(t)
	stranger := newRestoreKit(t, "Desktop")
	if _, err := stranger.create.Execute(t.Context(), getLegalWords()); err != nil {
		t.Fatal(err)
	}
	other := newRestoreKit(t, "Phone")
	if err := other.start.Execute(t.Context(), getLegalWords(), "", true); err != nil {
		t.Fatal(err)
	}
	if err := other.complete.Execute(t.Context(), syncPlugin, stranger.getChain(t)); err != nil {
		t.Fatal(err)
	}
	fresh := newRestoreKit(t, "Tablet")
	if err := fresh.start.Execute(t.Context(), getLegalWords(), made.ChainMark, false); err != nil {
		t.Fatal(err)
	}

	if err := fresh.complete.Execute(t.Context(), syncPlugin, other.getChain(t)); !errors.Is(err, identitydomain.ErrChainOutdated) {
		t.Errorf("error = %v, want ErrChainOutdated", err)
	}
}

func TestCompleteRestore_AcceptsTheChainOfTheMarkAndALongerOne(t *testing.T) {
	t.Parallel()
	_, current, made := kitOfRestoredPhone(t)
	fresh := newRestoreKit(t, "Tablet")
	if err := fresh.startKit.Execute(t.Context(), pick(t, made, 2, 3), made.ChainMark, false); err != nil {
		t.Fatal(err)
	}

	if err := fresh.complete.Execute(t.Context(), syncPlugin, current); err != nil {
		t.Fatalf("error = %v, want the restore to complete", err)
	}
	if _, err := fresh.get.Execute(t.Context()); err != nil {
		t.Errorf("GetIdentity error = %v", err)
	}
}

func TestStartRestore_RefusesAChainMarkThatIsNotAMark(t *testing.T) {
	t.Parallel()
	k := newRestoreKit(t, "Phone")

	err := k.start.Execute(t.Context(), getLegalWords(), "seven-ABC", false)

	if !errors.Is(err, identitydomain.ErrInvalidChainMark) {
		t.Errorf("error = %v, want ErrInvalidChainMark", err)
	}
	if pending, err := k.pending.Execute(t.Context()); err != nil || pending.IsPending {
		t.Errorf("pending = %+v, error = %v, want nothing pending", pending, err)
	}
}

func TestCompleteRestore_RotatesTheKeysSoTheKeysWrappedForTheWordsAreNotInUse(t *testing.T) {
	t.Parallel()
	desktop := newRestoreKit(t, "Desktop")
	if _, err := desktop.create.Execute(t.Context(), getLegalWords()); err != nil {
		t.Fatal(err)
	}
	before, err := identitylib.ParseChain(desktop.getChain(t))
	if err != nil {
		t.Fatal(err)
	}
	phone := newRestoreKit(t, "Phone")
	if err := phone.start.Execute(t.Context(), getLegalWords(), "", true); err != nil {
		t.Fatal(err)
	}

	if err := phone.complete.Execute(t.Context(), syncPlugin, desktop.getChain(t)); err != nil {
		t.Fatal(err)
	}

	after, err := identitylib.ParseChain(phone.getChain(t))
	if err != nil {
		t.Fatal(err)
	}
	if after.GetKeyHistory().Epoch() != before.GetKeyHistory().Epoch()+1 || after.GetKeyHistory().AccountBoxKey() == before.GetKeyHistory().AccountBoxKey() {
		t.Errorf("epoch = %d, want %d with new account keys", after.GetKeyHistory().Epoch(), before.GetKeyHistory().Epoch()+1)
	}
	state, err := phone.stored.ReadState(t.Context())
	if err != nil || len(state.Chain.GetRoster().ListActive()) != 2 {
		t.Errorf("devices = %+v, error = %v, want both devices in the chain for the person to check", state.Chain.GetRoster().ListActive(), err)
	}
}

func TestSignAsRecovery_StillSignsAfterARefusedJoin(t *testing.T) {
	t.Parallel()
	_, _, made := kitOfRestoredPhone(t)
	fresh := newRestoreKit(t, "Tablet")
	if err := fresh.start.Execute(t.Context(), getLegalWords(), made.ChainMark, false); err != nil {
		t.Fatal(err)
	}
	if err := fresh.complete.Execute(t.Context(), syncPlugin, nil); !errors.Is(err, identitydomain.ErrChainOutdated) {
		t.Fatalf("error = %v, want ErrChainOutdated", err)
	}

	signature, err := fresh.sign.Execute(t.Context(), syncPlugin, []byte("message"))

	root := fresh.getRootSignKey(t, getLegalWords())
	if err != nil || len(signature) != 64 || !identitylib.VerifyForRecovery(root, syncPlugin, []byte("message"), [64]byte(signature)) {
		t.Errorf("signature = %x, error = %v, want a signature of the recovery key for a later join", signature, err)
	}
}
