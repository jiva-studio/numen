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

	"github.com/jiva-studio/numen/plugins/connections-compute/backend/fakecompute"
)

func main() {
	address := flag.String("addr", "127.0.0.1:0", "address to listen on")
	token := flag.String("token", "", "session token every request must carry as a bearer")
	model := flag.String("model", fakecompute.Model, "model the vectors are named after")
	dimensions := flag.Int("dimensions", fakecompute.Dimensions, "width of the embedding vectors")
	limit := flag.Int("token-limit", -1, "tokens embedded before every request is answered 429; -1 for no limit")
	flag.Parse()

	fake := fakecompute.New(*token)
	fake.SetModel(*model, *dimensions)
	if *limit >= 0 {
		fake.SetTokenLimit(*limit)
	}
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
