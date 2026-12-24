// Command history serves the chat archive as a plugin process.
package main

import (
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/server"
	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/service"
)

func main() {
	server.Run(service.Mount)
}
