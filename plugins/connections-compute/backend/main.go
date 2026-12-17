// Command connections-compute serves speech.transcribe and the search source of Numen Compute as a process.
package main

import (
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/server"
	"github.com/jiva-studio/numen/plugins/connections-compute/backend/service"
)

func main() {
	server.Run(service.Mount)
}
