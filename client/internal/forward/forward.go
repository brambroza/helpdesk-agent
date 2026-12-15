// Package forward copies TCP connections between two networks.
//
// Why it exists: tsnet is a userspace tailnet that lives inside this
// process. RustDesk is a separate process and cannot see the tailnet, so
// the agent bridges it:
//
//	tailnet :21118  ──►  127.0.0.1:21118   (tech → this machine's RustDesk)
//
// The Tech Console does the reverse (local port → tailnet peer).
package forward

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net"
	"sync"
)

// DialFunc opens the outbound side for each accepted connection.
type DialFunc func(ctx context.Context) (net.Conn, error)

// Serve accepts on ln and pipes each connection to dial() until ctx ends.
func Serve(ctx context.Context, ln net.Listener, dial DialFunc, log *slog.Logger) error {
	if log == nil {
		log = slog.Default()
	}
	go func() { <-ctx.Done(); ln.Close() }()
	var wg sync.WaitGroup
	defer wg.Wait()
	for {
		in, err := ln.Accept()
		if err != nil {
			if ctx.Err() != nil || errors.Is(err, net.ErrClosed) {
				return ctx.Err()
			}
			return err
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			defer in.Close()
			out, err := dial(ctx)
			if err != nil {
				log.Warn("forward dial failed", "from", in.RemoteAddr(), "err", err)
				return
			}
			defer out.Close()
			pipe(in, out)
		}()
	}
}

func pipe(a, b net.Conn) {
	done := make(chan struct{}, 2)
	cp := func(dst, src net.Conn) {
		_, _ = io.Copy(dst, src)
		if cw, ok := dst.(interface{ CloseWrite() error }); ok {
			_ = cw.CloseWrite()
		}
		done <- struct{}{}
	}
	go cp(a, b)
	go cp(b, a)
	<-done
	<-done
}

// TCP returns a DialFunc to a fixed address on the OS network.
func TCP(addr string) DialFunc {
	return func(ctx context.Context) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "tcp", addr)
	}
}
