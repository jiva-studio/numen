package acpclient

import (
	"encoding/json"
	"strconv"
	"sync"

	"github.com/jiva-studio/numen/plugins/agents-acp/backend/ports"
)

// wire writes the JSON-RPC messages of a session to the program one at a time, and numbers its requests.
type wire struct {
	transport ports.Transport
	sendMu    sync.Mutex
	nextID    int
}

func (w *wire) nextRequestID() string {
	w.nextID++
	return strconv.Itoa(w.nextID)
}

func (w *wire) send(message rpcRequest) error {
	message.JSONRPC = "2.0"
	raw, err := json.Marshal(message)
	if err != nil {
		return err
	}
	w.sendMu.Lock()
	defer w.sendMu.Unlock()
	return w.transport.Send(raw)
}
