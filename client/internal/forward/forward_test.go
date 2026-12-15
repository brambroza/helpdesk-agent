package forward

import (
	"bufio"
	"context"
	"net"
	"testing"
)

func TestServeForwardsBothWays(t *testing.T) {
	// "RustDesk": echoes one line back in upper case.
	backend, _ := net.Listen("tcp", "127.0.0.1:0")
	defer backend.Close()
	go func() {
		c, err := backend.Accept()
		if err != nil {
			return
		}
		defer c.Close()
		line, _ := bufio.NewReader(c).ReadString('\n')
		_, _ = c.Write([]byte("ECHO " + line))
	}()

	front, _ := net.Listen("tcp", "127.0.0.1:0")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go Serve(ctx, front, TCP(backend.Addr().String()), nil)

	c, err := net.Dial("tcp", front.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	_, _ = c.Write([]byte("hello\n"))
	got, err := bufio.NewReader(c).ReadString('\n')
	if err != nil || got != "ECHO hello\n" {
		t.Fatalf("got %q, %v", got, err)
	}
}
