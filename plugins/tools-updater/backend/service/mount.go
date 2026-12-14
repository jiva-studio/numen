package service

import (
	"os"
	"runtime"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/hostcall"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/process"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/server"
	"github.com/jiva-studio/numen/plugins/tools-updater/backend/api"
	"github.com/jiva-studio/numen/plugins/tools-updater/backend/internal/adapter/feed"
	"github.com/jiva-studio/numen/plugins/tools-updater/backend/usecase/updates"
)

// appImageEnv names the variable the AppImage runtime sets to the path of the running AppImage.
const appImageEnv = "APPIMAGE"

func mount(s *server.Server, fetcher updates.Fetcher, releaser process.Releaser, installation updates.Installation) error {
	checker := updates.NewChecker(fetcher, installation)
	s.SetUpdateConfig(func(values map[string]string) { checker.Configure(values) })
	a := s.NewAPI(api.Service)
	server.Handle(a, api.MethodCheck, newCheckHandler(checker, releaser))
	server.Handle(a, api.MethodGetStatus, newStatusHandler(checker))
	// gomutants:disable-next-line RETURN_ERROR_NIL reason="Service and method names are valid compile-time constants."
	return a.Err()
}

// Mount registers the updater API on s for the installation the host and the environment name. The manifest is
// requested over the network, and each check releases the process through its registered host.
func Mount(s *server.Server) error {
	var releaser process.Releaser
	if endpoint, err := s.GetHostEndpoint(); err == nil {
		releaser = process.NewClient(endpoint)
	}
	return mount(s, feed.New(), releaser, getInstallation())
}

func getInstallation() updates.Installation {
	return updates.Installation{Store: hostcall.GetStore(), Arch: runtime.GOARCH, IsAppImage: os.Getenv(appImageEnv) != ""}
}
