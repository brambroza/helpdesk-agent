package rustdesk

import (
	"context"
	"strings"
	"testing"
)

func TestStartAndEndSessionRotatePassword(t *testing.T) {
	var calls [][]string
	c := New("/bin/rustdesk")
	c.run = func(_ context.Context, name string, args ...string) ([]byte, error) {
		calls = append(calls, append([]string{name}, args...))
		return []byte("ok"), nil
	}
	pw, err := c.StartSession(context.Background())
	if err != nil || len(pw) != 10 {
		t.Fatalf("pw=%q err=%v", pw, err)
	}
	if err := c.EndSession(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(calls) != 2 || calls[0][1] != "--password" || calls[0][2] != pw || calls[1][2] == pw {
		t.Fatalf("calls = %v", calls)
	}
}

func TestOTPAlphabet(t *testing.T) {
	pw, _ := OTP(200)
	if strings.ContainsAny(pw, "0O1lI") {
		t.Fatalf("look-alike in %q", pw)
	}
}
