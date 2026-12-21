// Command account serves Numen Account as a process.
package main

import (
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/server"
	"github.com/jiva-studio/numen/plugins/numen-account/backend/service"
)

func main() {
	server.Run(service.NewApp().Mount)
}
