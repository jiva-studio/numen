package restore

import (
	"bytes"
	"fmt"
	"slices"
	"strings"
	"time"
)

// UnrestoredKey is the prefix of the health item of the files of a vault a recovery could not bring back.
const UnrestoredKey = "restore-lost-files"

// UnrestoredWait is how long a file a recovery could not bring back goes unreported: another device that holds the
// file sends it within that time.
const UnrestoredWait = time.Hour

// UnrestoredFile is a file a recovery could not send because it is not downloaded on this device and the server lost
// its newest version. HeadRev is the head of its record at the recovery and RecordedAt the time of the recovery, in
// seconds since the Unix epoch. ServerRev and ServerVersion are the head the server held at the recovery, empty and 0
// when it held none: a pull takes any later head of the file in place of the version the server lost.
type UnrestoredFile struct {
	FileID        []byte `json:"fileId"`
	Path          string `json:"path"`
	HeadRev       []byte `json:"headRev"`
	RecordedAt    int64  `json:"recordedAt"`
	ServerRev     []byte `json:"serverRev"`
	ServerVersion uint64 `json:"serverVersion"`
}

// FindWaitingFile returns the file of the id whose record still holds the head the recovery left it at.
func FindWaitingFile(files []UnrestoredFile, fileID, headRev []byte) (UnrestoredFile, bool) {
	at := slices.IndexFunc(files, func(one UnrestoredFile) bool {
		return bytes.Equal(one.FileID, fileID) && bytes.Equal(one.HeadRev, headRev)
	})
	if at < 0 {
		return UnrestoredFile{}, false
	}
	return files[at], true
}

// GetOverdueFiles returns the files recorded at least UnrestoredWait before now.
func GetOverdueFiles(files []UnrestoredFile, now time.Time) []UnrestoredFile {
	var overdue []UnrestoredFile
	for _, file := range files {
		if !time.Unix(file.RecordedAt, 0).Add(UnrestoredWait).After(now) {
			overdue = append(overdue, file)
		}
	}
	return overdue
}

// GetUnrestoredText is what the warning of the files a recovery could not bring back says.
func GetUnrestoredText(count int) string {
	if count == 1 {
		return "1 file could not be restored: it was not downloaded on this device and the sync server lost it"
	}
	return fmt.Sprintf("%d files could not be restored: they were not downloaded on this device and the sync server lost them", count)
}

// GetUnrestoredDetail names the paths of the files in order, cut to at most limit bytes of valid UTF-8.
func GetUnrestoredDetail(files []UnrestoredFile, limit int) string {
	paths := make([]string, len(files))
	for i, file := range files {
		paths[i] = file.Path
	}
	slices.Sort(paths)
	detail := strings.Join(paths, ", ")
	if len(detail) > limit {
		detail = strings.ToValidUTF8(detail[:limit], "")
	}
	return detail
}
