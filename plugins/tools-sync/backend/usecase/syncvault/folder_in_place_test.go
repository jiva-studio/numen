package syncvault_test

import (
	"testing"
	"time"
)

const (
	projects    = "Projects"
	projectList = "project list"
	inFolder    = "Projects/Plan.md"
)

func (p *pair) replaceWithFolder(t *testing.T, path string) {
	t.Helper()
	p.b.Vaults.With(target).Remove(path)
	p.b.WriteNote(target, path+"/Plan.md", "tea")
}

func (p *pair) syncFolderComputer(t *testing.T) {
	t.Helper()
	if err := p.b.Sync(t.Context(), target); err != nil {
		t.Errorf("pass of the computer with the folder: %v, want none", err)
	}
	// Disk files carry the time of the machine, not of the test clock, so a new file settles from its first sighting.
	p.b.Clock.Advance(time.Minute)
	if err := p.b.Sync(t.Context(), target); err != nil {
		t.Errorf("second pass of the computer with the folder: %v, want none", err)
	}
	sync(t, p.a, source)
}

func TestSyncVault_ARemovalOfAFileThatIsAFolderHereLeavesTheFolderAndSyncsTheRest(t *testing.T) {
	p := newDiskPair(t)
	p.a.WriteNote(source, projects, projectList)
	sync(t, p.a, source)
	sync(t, p.b, target)
	p.replaceWithFolder(t, projects)
	p.a.Vaults.With(source).Remove(projects)
	sync(t, p.a, source)
	p.afterDelay()
	sync(t, p.a, source)
	p.a.WriteNote(source, "After.md", "after")
	sync(t, p.a, source)

	p.syncFolderComputer(t)

	wantNote(t, p.b, target, "After.md", "after")
	wantNote(t, p.b, target, inFolder, "tea")
	wantNote(t, p.a, source, inFolder, "tea")
}

func TestSyncVault_ARenameOfAFileThatIsAFolderHereLeavesTheFolderAndSyncsTheRest(t *testing.T) {
	p := newDiskPair(t)
	p.a.WriteNote(source, projects, projectList)
	sync(t, p.a, source)
	sync(t, p.b, target)
	p.replaceWithFolder(t, projects)
	p.moveFile(t, projects, "Old projects")
	p.a.WriteNote(source, "After.md", "after")
	sync(t, p.a, source)

	p.syncFolderComputer(t)

	wantNote(t, p.b, target, "Old projects", projectList)
	wantNote(t, p.b, target, "After.md", "after")
	wantNote(t, p.b, target, inFolder, "tea")
	wantNote(t, p.a, source, inFolder, "tea")
}

func TestSyncVault_AFolderMoveWithAFileThatIsAFolderHereLeavesTheFolderAndSyncsTheRest(t *testing.T) {
	p := newDiskPair(t)
	p.a.WriteNote(source, "Work/Projects", projectList)
	p.a.WriteNote(source, "Work/Notes.md", "notes")
	sync(t, p.a, source)
	sync(t, p.b, target)
	p.replaceWithFolder(t, "Work/Projects")
	p.moveFile(t, "Work", "Done")
	p.a.WriteNote(source, "After.md", "after")
	sync(t, p.a, source)

	p.syncFolderComputer(t)

	wantNote(t, p.b, target, "Done/Notes.md", "notes")
	wantNote(t, p.b, target, "Done/Projects", projectList)
	wantNote(t, p.b, target, "After.md", "after")
	wantNote(t, p.b, target, "Work/Projects/Plan.md", "tea")
	wantNote(t, p.a, source, "Work/Projects/Plan.md", "tea")
}
