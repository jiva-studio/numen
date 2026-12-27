package service

import (
	"slices"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/hosttest"
	"github.com/jiva-studio/numen/plugins/engines-ocr/backend/internal/adapter/pendingjson"
	"github.com/jiva-studio/numen/plugins/engines-ocr/backend/internal/adapter/progressjson"
	"github.com/jiva-studio/numen/plugins/engines-ocr/backend/usecase/feed"
	"github.com/jiva-studio/numen/plugins/engines-ocr/backend/usecase/recognition"
)

func (s *toolFixture) newAutomatic(t *testing.T) *feed.Automatic {
	t.Helper()
	follower := newFollower(s.launcher, func(id domain.VaultID) feed.Vault {
		return feed.Vault{Feed: s.vault.With(id), Store: s.vault.Store().With(id), Pending: pendingjson.Codec{}, Records: progressjson.Codec{}}
	}, nil)
	s.auto = feed.NewAutomatic(follower, s.launcher.GetShownVaultID, func(what string, err error) { t.Errorf("%s: %v", what, err) })
	t.Cleanup(s.auto.Close)
	return s.auto
}

func (s *toolFixture) deliver(t *testing.T, auto *feed.Automatic, event string) {
	t.Helper()
	if err := auto.HandleEvent(t.Context(), event); err != nil {
		t.Fatal(err)
	}
}

func TestAFilesChangedEventRecognizesTheScanOfTheFeedOnceInTheBackground(t *testing.T) {
	s := newToolFixture(t)
	auto := s.newAutomatic(t)
	auto.UpdateSettings(t.Context(), map[string]string{feed.SettingAutomatic: "true"})

	s.deliver(t, auto, "onFilesChanged:Physics")
	s.waitUntilStarted(t)
	s.deliver(t, auto, "onFilesChanged:Physics")
	close(s.recognizer.release)
	s.waitUntilFinished(t, recognition.GetTaskID("Physics", scanPath))
	s.deliver(t, auto, "onFilesChanged:Physics")

	if !hasRecognition(t, s.texts, scanPath) {
		t.Error("the scan has no recognition once its task ended")
	}
	if count := s.openCount.Load(); count != 1 {
		t.Errorf("the recognizer was opened %d times, want once", count)
	}
	if got := s.queue.calls.listUserStarted(); len(got) == 0 || slices.Contains(got, true) {
		t.Errorf("the run asked the queue as started by a person: %v", got)
	}
}

func TestAFilesChangedEventRecognizesNothingWhileTheSettingIsOff(t *testing.T) {
	s := newToolFixture(t)
	auto := s.newAutomatic(t)

	s.deliver(t, auto, "onFilesChanged:Physics")
	s.deliver(t, auto, hosttest.GetIndexChangedEvent("Physics"))

	s.checkNoRun(t)
}

func TestTurningTheSettingOnRecognizesTheScansOfTheShownVault(t *testing.T) {
	s := newToolFixture(t)
	auto := s.newAutomatic(t)

	auto.UpdateSettings(t.Context(), map[string]string{feed.SettingAutomatic: "true"})
	s.waitUntilStarted(t)
	close(s.recognizer.release)
	s.waitUntilFinished(t, recognition.GetTaskID("Physics", scanPath))

	if !hasRecognition(t, s.texts, scanPath) {
		t.Error("the scan has no recognition once its task ended")
	}
}

func TestTheUpdateWithARecognitionSkipsTheScan(t *testing.T) {
	s := newToolFixture(t)
	s.putRecognition(t)
	auto := s.newAutomatic(t)
	auto.UpdateSettings(t.Context(), map[string]string{feed.SettingAutomatic: "true"})

	s.deliver(t, auto, "onFilesChanged:Physics")

	s.checkNoRun(t)
}

func TestAScanChangedDuringItsRunIsRecognizedAgainWhenTheRunEnds(t *testing.T) {
	s := newToolFixture(t)
	auto := s.newAutomatic(t)
	auto.UpdateSettings(t.Context(), map[string]string{feed.SettingAutomatic: "true"})
	s.deliver(t, auto, "onFilesChanged:Physics")
	s.waitUntilStarted(t)

	raw, _, err := s.vault.Read(t.Context(), scanPath)
	if err != nil {
		t.Fatal(err)
	}
	edition := slices.Concat(raw, []byte("\n% the second edition\n"))
	s.vault.WriteFile(scanPath, string(edition))
	s.texts.WriteFile(scanPath, edition)
	s.deliver(t, auto, "onFilesChanged:Physics")
	close(s.recognizer.release)

	taskID := recognition.GetTaskID("Physics", scanPath)
	s.waitUntilFinished(t, taskID)
	delete(s.ended, taskID)
	s.waitUntilFinished(t, taskID)
	listing, err := s.texts.ListVersions(t.Context(), scanPath)
	if err != nil || listing.Live == "" {
		t.Errorf("the scan lists %+v (%v), want the recognition of its bytes live", listing, err)
	}
	if count := s.openCount.Load(); count != 2 {
		t.Errorf("the recognizer was opened %d times, want once for each edition", count)
	}
}
