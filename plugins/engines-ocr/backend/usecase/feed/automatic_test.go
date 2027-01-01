package feed_test

import (
	"context"
	"errors"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/engines-ocr/backend/domain/settings"

	"github.com/jiva-studio/numen/plugins/engines-ocr/backend/usecase/feed"
)

const filesChanged = "onFilesChanged:Physics"

var errNoVault = errors.New("no vault")

func getNoVault(context.Context) (domain.VaultID, error) { return "", errNoVault }

func turnOn(t *testing.T, auto *feed.Automatic) {
	t.Helper()
	auto.UpdateSettings(t.Context(), map[string]string{settings.SettingRecognizeMode: "always"})
}

func newAutomatic(t *testing.T, s *scene, shown func(context.Context) (domain.VaultID, error)) *feed.Automatic {
	t.Helper()
	return feed.NewAutomatic(s.follower, shown, func(what string, err error) { t.Errorf("%s: %v", what, err) })
}

func TestAnEventIsFollowedOnlyWhileTheSettingIsOn(t *testing.T) {
	s := newScene(t, ohm)
	auto := newAutomatic(t, s, getNoVault)
	defer auto.Close()
	for _, mode := range []string{"", "off", "unexpected"} {
		auto.UpdateSettings(t.Context(), map[string]string{settings.SettingRecognizeMode: mode})
		if err := auto.HandleEvent(t.Context(), filesChanged); err != nil {
			t.Fatal(err)
		}
	}
	s.checkStartedPaths(t)
	if got := s.space.Feed.ListQueries(); len(got) != 0 {
		t.Errorf("disabled recognition read the feed %+v", got)
	}

	auto.UpdateSettings(t.Context(), map[string]string{settings.SettingRecognizeMode: "whenNoTextLayer"})
	if err := auto.HandleEvent(t.Context(), "onIndexChanged:Physics"); err != nil {
		t.Fatal(err)
	}
	s.checkStartedPaths(t)
	if err := auto.HandleEvent(t.Context(), filesChanged); err != nil {
		t.Fatal(err)
	}
	s.checkStartedPaths(t, ohm)
}

func TestAnEventReturnsTheErrorOfTheUpdate(t *testing.T) {
	s := newScene(t, ohm)
	auto := newAutomatic(t, s, getNoVault)
	defer auto.Close()
	turnOn(t, auto)
	s.space.Folder.SetError("Read", errDisk)

	if err := auto.HandleEvent(t.Context(), filesChanged); !errors.Is(err, errDisk) {
		t.Errorf("HandleEvent = %v, want %v", err, errDisk)
	}
}

func TestTurningTheSettingOnFollowsTheShownVaultOnce(t *testing.T) {
	s := newScene(t, ohm)
	asked := make(chan struct{}, 2)
	auto := newAutomatic(t, s, func(context.Context) (domain.VaultID, error) {
		asked <- struct{}{}
		return "Physics", nil
	})

	turnOn(t, auto)
	turnOn(t, auto)
	<-asked
	s.waitUntilStarted(t, ohm)
	auto.Close()

	if len(asked) != 0 {
		t.Error("the shown vault was asked for twice")
	}
}

func TestTheShownVaultThatIsNotThereIsNotReported(t *testing.T) {
	s := newScene(t, ohm)
	asked := make(chan struct{})
	auto := newAutomatic(t, s, func(context.Context) (domain.VaultID, error) {
		close(asked)
		return "", errNoVault
	})

	turnOn(t, auto)
	<-asked
	auto.Close()

	s.checkStartedPaths(t)
}

func TestAFailedUpdateOfTheShownVaultIsReported(t *testing.T) {
	s := newScene(t, ohm)
	s.space.Folder.SetError("Read", errDisk)
	reported := make(chan error, 1)
	auto := feed.NewAutomatic(s.follower, func(context.Context) (domain.VaultID, error) { return "Physics", nil },
		func(_ string, err error) { reported <- err })

	turnOn(t, auto)
	err := <-reported
	auto.Close()

	if !errors.Is(err, errDisk) {
		t.Errorf("reported %v, want %v", err, errDisk)
	}
}

func TestCloseCancelsTheWorkOfTurningTheSettingOn(t *testing.T) {
	s := newScene(t, ohm)
	entered, canceled := make(chan struct{}), make(chan error, 1)
	auto := newAutomatic(t, s, func(ctx context.Context) (domain.VaultID, error) {
		close(entered)
		<-ctx.Done()
		canceled <- ctx.Err()
		return "Physics", nil
	})

	turnOn(t, auto)
	<-entered
	auto.Close()

	if err := <-canceled; !errors.Is(err, context.Canceled) {
		t.Errorf("the context of the work ended with %v, want %v", err, context.Canceled)
	}
	s.checkStartedPaths(t)
}

func TestTheEndOfARunStartsTheChangedScanOnlyWhileTheSettingIsOn(t *testing.T) {
	s := newScene(t, ohm)
	auto := newAutomatic(t, s, getNoVault)
	s.update(t)
	s.addChange(host.EventFileChanged, 1, ohm)
	s.update(t)
	s.runs.finish(ohm, false)

	auto.HandleRunEnd(t.Context(), "Physics", ohm)
	s.checkStartedPaths(t, ohm)

	turnOn(t, auto)
	auto.HandleRunEnd(t.Context(), "Physics", ohm)
	s.checkStartedPaths(t, ohm, ohm)

	s.addChange(host.EventFileChanged, 1, ohm)
	s.update(t)
	s.runs.finish(ohm, false)
	auto.Close()
	auto.HandleRunEnd(t.Context(), "Physics", ohm)
	s.checkStartedPaths(t, ohm, ohm)
}

func TestAFailedUpdateAtTheEndOfARunIsReported(t *testing.T) {
	s := newScene(t, ohm)
	var reported []error
	auto := feed.NewAutomatic(s.follower, getNoVault, func(_ string, err error) { reported = append(reported, err) })
	defer auto.Close()
	turnOn(t, auto)
	s.update(t)
	s.addChange(host.EventFileChanged, 1, ohm)
	s.update(t)
	s.runs.finish(ohm, true)
	s.space.Folder.SetError("Write "+feed.PendingFile, errDisk)

	auto.HandleRunEnd(t.Context(), "Physics", ohm)

	if len(reported) != 1 || !errors.Is(reported[0], errDisk) {
		t.Errorf("reported %v, want %v", reported, errDisk)
	}
}
