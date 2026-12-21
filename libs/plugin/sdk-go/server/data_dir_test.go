package server

import (
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/cache"
)

// Two linked servers read the data directory each was registered with, whatever the environment of the process holds.
func TestALinkedServerReadsTheDataDirectoryOfItsOwnVariables(t *testing.T) {
	t.Setenv(cache.EnvDataDir, "/var/lib/numen/process")
	read := map[string]string{}
	for _, name := range []string{"orchard", "garden"} {
		vars := map[string]string{tokenVar: name + "-token", cache.EnvDataDir: "/var/lib/numen/" + name}
		if _, err := NewLinkedHandler(vars, func(s *Server) error {
			dir, err := s.GetDataDir()
			read[name] = dir
			return err
		}); err != nil {
			t.Fatal(err)
		}
	}

	if read["orchard"] != "/var/lib/numen/orchard" || read["garden"] != "/var/lib/numen/garden" {
		t.Errorf("the linked servers read %v, want the directory of each", read)
	}
}

func TestALinkedServerWithoutADataDirectoryIsGrantedNone(t *testing.T) {
	t.Setenv(cache.EnvDataDir, "/var/lib/numen/process")
	var err error
	if _, mountErr := NewLinkedHandler(map[string]string{tokenVar: "orchard-token"}, func(s *Server) error {
		_, err = s.GetDataDir()
		return nil
	}); mountErr != nil {
		t.Fatal(mountErr)
	}

	if err == nil {
		t.Error("a linked server registered without a data directory was granted one")
	}
}

func TestAPluginProcessReadsTheDataDirectoryOfItsEnvironment(t *testing.T) {
	t.Setenv(cache.EnvDataDir, "/var/lib/numen/orchard")

	dir, err := New().GetDataDir()

	if err != nil || dir != "/var/lib/numen/orchard" {
		t.Errorf("the process read %q, %v, want its environment", dir, err)
	}
}
