package link

import (
	"errors"
	"fmt"
	"maps"
	"testing"

	"github.com/jiva-studio/numen/plugins/tools-media-importer/backend/domain/fetch"
)

func TestAFailedTaskReportsAKeyAndParams(t *testing.T) {
	boom := errors.New("exit status 1")
	for name, one := range map[string]struct {
		err    error
		key    string
		params map[string]string
	}{
		"an untrusted certificate": {
			fmt.Errorf("fetch: %w", &fetch.CertificateError{Err: boom}), "error.untrustedCertificate", nil,
		},
		"an extension": {&extensionError{extension: ".exe"}, "error.notPlayed", map[string]string{"extension": ".exe"}},
		"a size":       {&fetch.SizeError{Bytes: 4096}, "error.tooLargeBytes", map[string]string{"bytes": "4096"}},
		"a skipped download": {
			&fetch.OutputError{Reason: ErrTooLarge, Output: "Aborting."}, "error.tooLarge", nil,
		},
		"an empty download": {
			&fetch.OutputError{Reason: fetch.ErrNothingDownloaded, Output: "no video"}, "error.nothingPublished", nil,
		},
		"a copy past the limit": {ErrTooLarge, "error.tooLarge", nil},
		"no media":              {fetch.ErrNothingDownloaded, "error.nothingPublished", nil},
		"another failure":       {boom, "error.notDownloaded", nil},
	} {
		t.Run(name, func(t *testing.T) {
			s := newStubbedLinks(t)
			s.fetcher.copyErr = one.err

			if _, err := s.Copy(t.Context(), s.create(t, "https://example.com/a"), fetch.MediaVideo); !errors.Is(err, one.err) {
				t.Fatalf("Copy = %v, want %v", err, one.err)
			}

			tasks := s.queue.ListTasks()
			if len(tasks) != 1 || tasks[0].FailureReason != one.key || !maps.Equal(tasks[0].Params, one.params) {
				t.Errorf("the tasks are %+v, want one failed with %s of %v", tasks, one.key, one.params)
			}
		})
	}
}
