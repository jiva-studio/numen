package restore

import "slices"

// Progress is the result and the position of one pull.
type Progress struct {
	result  PullResult
	next    uint64
	holdSeq uint64
	isHeld  bool
	isRead  bool
}

// NewProgress returns the progress of a pull that has read nothing.
func NewProgress() *Progress {
	return &Progress{
		result: PullResult{Verdict: Same, EpochID: nil, Applied: nil, Conflicts: nil, Unverified: 0, Resolved: nil, Unsaved: nil, IsComplete: false},
		next:   0, holdSeq: 0, isHeld: false, isRead: false,
	}
}

// Hold keeps the position before the change, so the next pull reads it again.
func (p *Progress) Hold(seq uint64) {
	if !p.isHeld || seq-1 < p.holdSeq {
		p.holdSeq, p.isHeld = seq-1, true
	}
}

// AddConflict reports the file as left in conflict and holds its change.
func (p *Progress) AddConflict(path string, seq uint64) {
	p.ReportConflict(path)
	p.Hold(seq)
}

// ReportConflict reports the file as left in conflict without holding a change, for a file no change names.
func (p *Progress) ReportConflict(path string) {
	if !slices.Contains(p.result.Conflicts, path) {
		p.result.Conflicts = append(p.result.Conflicts, path)
	}
}

// AddUnsaved reports the file as one the host could not write and holds its change.
func (p *Progress) AddUnsaved(path string, seq uint64) {
	if !slices.Contains(p.result.Unsaved, path) {
		p.result.Unsaved = append(p.result.Unsaved, path)
	}
	p.Hold(seq)
}

// AddApplied reports the files as written into the vault.
func (p *Progress) AddApplied(paths ...string) {
	p.result.Applied = append(p.result.Applied, paths...)
}

// AddResolved reports the file as settled by keeping a copy of the local edit.
func (p *Progress) AddResolved(path string) {
	p.result.Resolved = append(p.result.Resolved, path)
}

// AddUnverified counts a revision that did not open or verify.
func (p *Progress) AddUnverified() {
	p.result.Unverified++
}

// SetVerdict records what the server says about its state against the state this device knows.
func (p *Progress) SetVerdict(epochID []byte, verdict Verdict) {
	p.result.EpochID, p.result.Verdict = epochID, verdict
}

// IsSame reports whether the server is in the state this device knows.
func (p *Progress) IsSame() bool {
	return p.result.Verdict == Same
}

// FinishReading records that the pull read every change of the server and settled the removals.
func (p *Progress) FinishReading() { p.isRead = true }

// GetResult returns the files the pull applied, settled, left in conflict or left unsaved, and the verdict of the
// server.
func (p *Progress) GetResult() PullResult {
	result := p.result
	result.IsComplete = p.isRead && !p.isHeld && p.IsSame() && len(result.Conflicts)+len(result.Unsaved)+result.Unverified == 0
	return result
}

// Advance moves the position to the end of the page read.
func (p *Progress) Advance(next uint64) {
	p.next = next
}

// GetPosition returns the position to save: the end of the pages read, or the change before the first one held.
func (p *Progress) GetPosition() uint64 {
	if p.isHeld {
		return min(p.next, p.holdSeq)
	}
	return p.next
}
