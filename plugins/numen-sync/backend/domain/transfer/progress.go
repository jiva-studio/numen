package transfer

// Progress is how far a vault is synced: the bytes of its notes, those kept only on the server, and the files that wait
// to be sent or brought down.
type Progress struct {
	Syncing       bool
	SyncedBytes   uint64
	TotalBytes    uint64
	PendingFiles  int
	OnDemandFiles int
	OnDemandBytes uint64
}

// NewProgress returns the progress of a vault from its records, the size of each file that is not downloaded by path,
// the paths that wait for an upload or a download, and whether a pass moves bytes of files now. An absent file without a
// record of a confirmed revision waits to be sent.
func NewProgress(records []FileRecord, absent map[string]int64, waiting map[string]bool, isMoving bool) Progress {
	one := Progress{Syncing: isMoving || len(waiting) > 0, SyncedBytes: 0, TotalBytes: 0, PendingFiles: 0, OnDemandFiles: 0, OnDemandBytes: 0}
	confirmed := getConfirmedPaths(records)
	unconfirmed := 0
	for path, size := range absent {
		if !confirmed[path] {
			if !waiting[path] {
				unconfirmed++
			}
			continue
		}
		one.OnDemandBytes += uint64(max(size, 0))
		if !waiting[path] {
			one.OnDemandFiles++
		}
	}
	for _, record := range records {
		if _, isAbsent := absent[record.Path]; !isAbsent || !confirmed[record.Path] {
			one.SyncedBytes += getStoredSize(record)
		}
	}
	one.PendingFiles = len(waiting) + unconfirmed
	one.TotalBytes = one.SyncedBytes + one.OnDemandBytes
	return one
}

func getStoredSize(record FileRecord) uint64 {
	if record.BlobSize != 0 {
		return record.BlobSize
	}
	return uint64(max(record.Size, 0))
}

func getConfirmedPaths(records []FileRecord) map[string]bool {
	confirmed := make(map[string]bool, len(records))
	for _, record := range records {
		if len(record.HeadRev) > 0 {
			confirmed[record.Path] = true
		}
	}
	return confirmed
}
