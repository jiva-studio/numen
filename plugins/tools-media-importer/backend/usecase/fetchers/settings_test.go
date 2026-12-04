package fetchers

import (
	"slices"
	"testing"
)

func TestTheSettingsNameThePrograms(t *testing.T) {
	values := parseValues(map[string]string{"ytDlp": "/custom/yt-dlp", "ffmpeg": "/custom/ffmpeg"}, getDefaultValues())
	if !slices.Equal(values.Programs.Video.Command, []string{"/custom/yt-dlp"}) || !slices.Equal(values.Programs.Sound.Command, []string{"/custom/ffmpeg"}) {
		t.Errorf("the programs are %v and %v", values.Programs.Video.Command, values.Programs.Sound.Command)
	}
	values = parseValues(map[string]string{"ytDlp": "", "ffmpeg": ""}, values)
	if len(values.Programs.Video.Command) != 0 || len(values.Programs.Sound.Command) != 0 {
		t.Errorf("cleared settings leave %v and %v", values.Programs.Video.Command, values.Programs.Sound.Command)
	}
}

func TestTheProgramsAreNotReadFromTheSnakeCaseKey(t *testing.T) {
	before := getDefaultValues()
	after := parseValues(map[string]string{"yt_dlp": "/custom/yt-dlp"}, before)
	if !slices.Equal(after.Programs.Video.Command, before.Programs.Video.Command) {
		t.Errorf("the video program is %v, want it unchanged at %v", after.Programs.Video.Command, before.Programs.Video.Command)
	}
}

func TestTextsAreDownloadedAutomaticallyOnlyWithTheSettingOn(t *testing.T) {
	values := getDefaultValues()
	if values.Fetch.IsTextDownloadAutomatic {
		t.Error("texts are downloaded automatically by default")
	}
	values = parseValues(map[string]string{"downloadCaptionsAutomatically": "true"}, values)
	if !values.Fetch.IsTextDownloadAutomatic {
		t.Error("the setting on does not download texts automatically")
	}
	values = parseValues(map[string]string{"copyMaxSizeMb": "10"}, values)
	if !values.Fetch.IsTextDownloadAutomatic {
		t.Error("another setting turned the automatic download off")
	}
	values = parseValues(map[string]string{"downloadCaptionsAutomatically": "false"}, values)
	if values.Fetch.IsTextDownloadAutomatic {
		t.Error("the setting off still downloads texts automatically")
	}
}

func TestTheProgramsTakeTheLargestCopy(t *testing.T) {
	values := getDefaultValues()
	if values.Programs.CopyMaxSize != defaultCopyMaxSize {
		t.Errorf("the programs take a largest copy of %d by default, want %d", values.Programs.CopyMaxSize, defaultCopyMaxSize)
	}
	values = parseValues(map[string]string{"copyMaxSizeMb": "20"}, values)
	if values.Programs.CopyMaxSize != 20<<20 {
		t.Errorf("the programs take a largest copy of %d, want %d", values.Programs.CopyMaxSize, 20<<20)
	}
}
