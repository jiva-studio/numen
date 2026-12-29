package note

import "testing"

func TestARevisionOfAFileOfTheServiceFolderIsAcceptedWhenItsNameFitsEveryPlatform(t *testing.T) {
	for filePath, want := range map[string]bool{
		".numen/demo/atlas.db": true,
		".numen/demo/con.db":   false,
		".numen/demo/../x.db":  false,
		".git/config":          false,
		"notes/atlas.md":       true,
	} {
		if err := checkRevisionPath(filePath); (err == nil) != want {
			t.Errorf("checkRevisionPath(%q) = %v, want accepted %v", filePath, err, want)
		}
	}
	if CheckRemotePath(".numen/demo/atlas.db") == nil {
		t.Error("CheckRemotePath accepted a path of the service folder, which no share may hold")
	}
}
