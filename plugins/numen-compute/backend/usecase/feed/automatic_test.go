package feed_test

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"

	"github.com/jiva-studio/numen/plugins/numen-compute/backend/internal/adapter/pendingjson"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/internal/testsupport"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/usecase/feed"
)

const filesChanged = "onFilesChanged:Lectures"

var errNoVault = errors.New("no vault")

func getNoVault(context.Context) (domain.VaultID, error) { return "", errNoVault }

func turnOn(t *testing.T, auto *feed.Automatic) {
	t.Helper()
	auto.UpdateSettings(t.Context(), map[string]string{feed.SettingAutomatic: "true"})
}

func newAutomatic(t *testing.T, s *scene, shown func(context.Context) (domain.VaultID, error)) *feed.Automatic {
	t.Helper()
	return feed.NewAutomatic(s.follower, shown, func(what string, err error) { t.Errorf("%s: %v", what, err) })
}

func TestAnEventIsFollowedOnlyWhileTheSettingIsOn(t *testing.T) {
	s := newScene(t, ohm)
	auto := newAutomatic(t, s, getNoVault)
	defer auto.Close()
	auto.UpdateSettings(t.Context(), map[string]string{feed.SettingAutomatic: "false"})

	if err := auto.HandleEvent(t.Context(), filesChanged); err != nil {
		t.Fatal(err)
	}
	s.checkStartedPaths(t)

	turnOn(t, auto)
	if err := auto.HandleEvent(t.Context(), "onIndexChanged:Lectures"); err != nil {
		t.Fatal(err)
	}
	s.checkStartedPaths(t)
	if err := auto.HandleEvent(t.Context(), filesChanged); err != nil {
		t.Fatal(err)
	}
	s.checkStartedPaths(t, ohm)
}

func TestTheShownVaultIsNotAskedForWhileTheSettingStaysOff(t *testing.T) {
	auto := newAutomatic(t, newScene(t, ohm), func(context.Context) (domain.VaultID, error) {
		t.Error("the shown vault was asked for")
		return "", errNoVault
	})

	auto.UpdateSettings(t.Context(), map[string]string{feed.SettingAutomatic: "false"})
	auto.Close()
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
		return "Lectures", nil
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
	auto := feed.NewAutomatic(s.follower, func(context.Context) (domain.VaultID, error) { return "Lectures", nil },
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
		return "Lectures", nil
	})

	turnOn(t, auto)
	<-entered
	auto.Close()

	if err := <-canceled; !errors.Is(err, context.Canceled) {
		t.Errorf("the context of the work ended with %v, want %v", err, context.Canceled)
	}
	s.checkStartedPaths(t)
}

func TestCloseWaitsForTheWorkOfTurningTheSettingOn(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		proceed, closed := make(chan struct{}), make(chan struct{})
		auto := newAutomatic(t, newScene(t, ohm), func(ctx context.Context) (domain.VaultID, error) {
			<-proceed
			return "", ctx.Err()
		})
		turnOn(t, auto)

		go func() {
			auto.Close()
			close(closed)
		}()
		synctest.Wait()

		select {
		case <-closed:
			t.Error("the close ended before the work")
		default:
		}
		close(proceed)
		<-closed
	})
}

func TestTheEndOfARunStartsTheChangedRecordingOnlyWhileTheSettingIsOn(t *testing.T) {
	s := newScene(t, ohm)
	auto := newAutomatic(t, s, getNoVault)
	s.update(t)
	s.addChange(host.EventFileChanged, 1, ohm)
	s.update(t)
	s.runs.finish(ohm, false)

	auto.HandleRunEnd(t.Context(), "Lectures", ohm)
	s.checkStartedPaths(t, ohm)

	turnOn(t, auto)
	auto.HandleRunEnd(t.Context(), "Lectures", ohm)
	s.checkStartedPaths(t, ohm, ohm)

	s.addChange(host.EventFileChanged, 1, ohm)
	s.update(t)
	s.runs.finish(ohm, false)
	auto.Close()
	auto.HandleRunEnd(t.Context(), "Lectures", ohm)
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

	auto.HandleRunEnd(t.Context(), "Lectures", ohm)

	if len(reported) != 1 || !errors.Is(reported[0], errDisk) {
		t.Errorf("reported %v, want %v", reported, errDisk)
	}
}

func TestTheShownVaultIsNotFollowedWhenTheSettingIsTurnedOffMeanwhile(t *testing.T) {
	s := newScene(t, ohm)
	asked, answer := make(chan struct{}), make(chan struct{})
	auto := newAutomatic(t, s, func(context.Context) (domain.VaultID, error) {
		close(asked)
		<-answer
		return "Lectures", nil
	})
	turnOn(t, auto)
	<-asked

	auto.UpdateSettings(t.Context(), map[string]string{feed.SettingAutomatic: "false"})
	close(answer)
	auto.Close()

	s.checkStartedPaths(t)
}

// endlessRead is a store folder whose reads wait until they are canceled.
type endlessRead struct {
	*testsupport.Folder
	entered chan struct{}
}

func (e endlessRead) Read(ctx context.Context, _ string) ([]byte, error) {
	close(e.entered)
	<-ctx.Done()
	return nil, ctx.Err()
}

func TestAnUpdateCanceledByTheCloseIsNotReported(t *testing.T) {
	s := newScene(t)
	entered := make(chan struct{})
	s.follower = feed.New(func(domain.VaultID) feed.Vault {
		return feed.Vault{Feed: s.space.Feed, Store: endlessRead{Folder: s.space.Folder, entered: entered}, Pending: pendingjson.Codec{}}
	}, s.runs, func(string, error) {})
	auto := newAutomatic(t, s, func(context.Context) (domain.VaultID, error) { return "Lectures", nil })
	turnOn(t, auto)
	<-entered

	auto.Close()
}
