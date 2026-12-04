package server

import (
	"context"
	"errors"
	"fmt"
	"net"
	"strconv"
	"strings"
)

// listenerPort is the name and the bound port of a listener opened by OpenListener.
type listenerPort struct {
	name string
	port int
}

var errDuplicateListener = errors.New("the listener is already open")

func (p *processIO) listen(ctx context.Context) (int, error) {
	if p.listener != nil {
		return p.actualPort, nil
	}
	var listenConfig net.ListenConfig
	ln, err := listenConfig.Listen(ctx, "tcp", fmt.Sprintf("127.0.0.1:%d", p.port))
	if err != nil {
		return 0, fmt.Errorf("listen on 127.0.0.1:%d: %w", p.port, err)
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

func (p *processIO) getPort() int {
	if p.actualPort != 0 {
		return p.actualPort
	}
	return p.port
}

func (p *processIO) closeListener() error {
	if err := p.listener.Close(); err != nil && !errors.Is(err, net.ErrClosed) {
		return fmt.Errorf("close listener: %w", err)
	}
	return nil
}

func (p *processIO) openListener(name string) (net.Listener, error) {
	for _, entry := range p.listeners {
		if entry.name == name {
			return nil, fmt.Errorf("open listener %s: %w", name, errDuplicateListener)
		}
	}
	ln, err := new(net.ListenConfig).Listen(context.Background(), "tcp", "127.0.0.1:0")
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

func (p *processIO) formatReadyLine() string {
	var line strings.Builder
	line.WriteString("NUMEN_READY port=" + strconv.Itoa(p.actualPort))
	for _, entry := range p.listeners {
		line.WriteString(" listener." + entry.name + "=" + strconv.Itoa(entry.port))
	}
	line.WriteString("\n")
	return line.String()
}
