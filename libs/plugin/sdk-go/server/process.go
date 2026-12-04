package server

import (
	"fmt"
	"io"
	"net"
	"os"
	"os/signal"
)

// processIO is what a plugin process shares with the host that started it: the ports it listens on, the
// ready line on standard output that reports them, standard input whose end means the host is gone, and
// the signals that stop it.
type processIO struct {
	port       int
	stdout     io.Writer
	stdin      io.Reader
	signals    []os.Signal
	listener   net.Listener
	actualPort int
	listeners  []listenerPort
}

func (p *processIO) announceReady() error {
	if p.stdout == nil {
		return nil
	}
	if _, err := io.WriteString(p.stdout, p.formatReadyLine()); err != nil {
		return fmt.Errorf("write ready line: %w", err)
	}
	return nil
}

func (p *processIO) watchStdin() <-chan struct{} {
	stdinEOF := make(chan struct{})
	if p.stdin == nil {
		return stdinEOF
	}
	go func() {
		buf := make([]byte, 1)
		for {
			n, err := p.stdin.Read(buf)
			if err != nil || n == 0 {
				close(stdinEOF)
				return
			}
		}
	}()
	return stdinEOF
}

func (p *processIO) notifySignals() (<-chan os.Signal, func()) {
	// gomutants:disable-next-line reason="the capacity of the made value does not change what the function returns"
	sigCh := make(chan os.Signal, 1)
	// gomutants:disable-next-line reason="a server given no signals installs none, and the test of the shutdown has to send one to prove the opposite"
	if len(p.signals) == 0 {
		return sigCh, func() {}
	}
	signal.Notify(sigCh, p.signals...)
	return sigCh, func() { signal.Stop(sigCh) }
}
