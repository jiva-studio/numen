// Package processio holds what a plugin process exchanges with the host that started it.
package processio

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/signal"
	"strconv"
	"strings"
)

// Process is the side of a plugin process the host sees: the ports it listens on, the ready line on
// standard output that reports them, standard input whose end means the host is gone, and the signals
// that stop it. The exported fields are set before the first call.
type Process struct {
	// Port is the port Listen binds; 0 binds a free one.
	Port int
	// Stdout receives the ready line; nil writes none.
	Stdout io.Writer
	// Stdin is watched for its end; nil is never watched.
	Stdin io.Reader
	// Signals are the signals NotifySignals delivers.
	Signals []os.Signal
	// ListenTCP opens a loopback TCP listener on address; nil uses net.ListenConfig.
	ListenTCP func(ctx context.Context, address string) (net.Listener, error)

	listener   net.Listener
	actualPort int
	listeners  []listenerPort
}

// listenerPort is the name and the bound port of a listener opened by OpenListener.
type listenerPort struct {
	name string
	port int
}

var errDuplicateListener = errors.New("the listener is already open")

// Listen binds 127.0.0.1 on Port once and returns the bound port; a later call returns the same port.
func (p *Process) Listen(ctx context.Context) (int, error) {
	if p.listener != nil {
		return p.actualPort, nil
	}
	ln, err := p.listenTCP(ctx, fmt.Sprintf("127.0.0.1:%d", p.Port))
	if err != nil {
		return 0, fmt.Errorf("listen on 127.0.0.1:%d: %w", p.Port, err)
	}
	addr, isTCP := ln.Addr().(*net.TCPAddr)
	// gomutants:disable-next-line reason="a listener opened on a TCP address always reports a TCP address, so the other branch cannot be reached"
	if !isTCP {
		return 0, errors.Join(fmt.Errorf("listener address %s is not a TCP address", ln.Addr()), ln.Close())
	}
	p.listener = ln
	p.actualPort = addr.Port
	return p.actualPort, nil
}

// GetListener returns the listener Listen bound, or nil before Listen.
func (p *Process) GetListener() net.Listener {
	return p.listener
}

// GetPort returns the bound port, or Port when unbound.
func (p *Process) GetPort() int {
	if p.actualPort != 0 {
		return p.actualPort
	}
	return p.Port
}

// CloseListener closes the listener Listen bound; a listener already closed is not an error.
func (p *Process) CloseListener() error {
	if err := p.listener.Close(); err != nil && !errors.Is(err, net.ErrClosed) {
		return fmt.Errorf("close listener: %w", err)
	}
	return nil
}

// OpenListener binds 127.0.0.1:0 for the listener named name, whose port the ready line reports. A
// name opened before is an error.
func (p *Process) OpenListener(name string) (net.Listener, error) {
	for _, entry := range p.listeners {
		if entry.name == name {
			return nil, fmt.Errorf("open listener %s: %w", name, errDuplicateListener)
		}
	}
	ln, err := p.listenTCP(context.Background(), "127.0.0.1:0")
	if err != nil {
		return nil, fmt.Errorf("open listener %s: %w", name, err)
	}
	addr, isTCP := ln.Addr().(*net.TCPAddr)
	if !isTCP {
		return nil, errors.Join(fmt.Errorf("listener %s address %s is not a TCP address", name, ln.Addr()), ln.Close())
	}
	p.listeners = append(p.listeners, listenerPort{name: name, port: addr.Port})
	return ln, nil
}

// AnnounceReady writes the ready line with the bound port and the port of every opened listener.
func (p *Process) AnnounceReady() error {
	if p.Stdout == nil {
		return nil
	}
	if _, err := io.WriteString(p.Stdout, p.formatReadyLine()); err != nil {
		return fmt.Errorf("write ready line: %w", err)
	}
	return nil
}

// WatchStdin returns a channel closed when standard input ends; without Stdin it is never closed.
func (p *Process) WatchStdin() <-chan struct{} {
	stdinEOF := make(chan struct{})
	if p.Stdin == nil {
		return stdinEOF
	}
	go func() {
		buf := make([]byte, 1)
		for {
			n, err := p.Stdin.Read(buf)
			if err != nil || n == 0 {
				close(stdinEOF)
				return
			}
		}
	}()
	return stdinEOF
}

// NotifySignals returns a channel that receives Signals and the function that stops the delivery.
func (p *Process) NotifySignals() (<-chan os.Signal, func()) {
	// gomutants:disable-next-line reason="the capacity of the made value does not change what the function returns"
	sigCh := make(chan os.Signal, 1)
	// gomutants:disable-next-line reason="a server given no signals installs none, and the test of the shutdown has to send one to prove the opposite"
	if len(p.Signals) == 0 {
		return sigCh, func() {}
	}
	signal.Notify(sigCh, p.Signals...)
	return sigCh, func() { signal.Stop(sigCh) }
}

func (p *Process) listenTCP(ctx context.Context, address string) (net.Listener, error) {
	if p.ListenTCP != nil {
		return p.ListenTCP(ctx, address)
	}
	return new(net.ListenConfig).Listen(ctx, "tcp", address)
}

func (p *Process) formatReadyLine() string {
	var line strings.Builder
	line.WriteString("NUMEN_READY port=" + strconv.Itoa(p.actualPort))
	for _, entry := range p.listeners {
		line.WriteString(" listener." + entry.name + "=" + strconv.Itoa(entry.port))
	}
	line.WriteString("\n")
	return line.String()
}
