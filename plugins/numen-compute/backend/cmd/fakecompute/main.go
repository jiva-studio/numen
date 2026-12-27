// Command fakecompute serves the fake Compute server on a local port for the end-to-end tests. It prints the
// address it listens on, then serves until it is stopped.
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"time"

	"github.com/jiva-studio/numen/plugins/numen-compute/backend/fakecompute"
)

func main() {
	address := flag.String("addr", "127.0.0.1:0", "address to listen on")
	model := flag.String("model", fakecompute.Model, "model the vectors are named after")
	dimensions := flag.Int("dimensions", fakecompute.Dimensions, "width of the embedding vectors")
	flag.Parse()

	fake := fakecompute.New()
	fake.SetModel(*model, *dimensions)
	listener, err := (&net.ListenConfig{}).Listen(context.Background(), "tcp", *address)
	if err != nil {
		log.Fatal(err)
	}
	if _, err := fmt.Fprintf(os.Stdout, "http://%s\n", listener.Addr()); err != nil {
		log.Fatal(err)
	}
	server := &http.Server{Handler: fake, ReadHeaderTimeout: 10 * time.Second}
	log.Fatal(server.Serve(listener))
}
