// Package rustdesk controls the locally installed (unmodified) RustDesk
// binary through its command line. We never patch RustDesk itself, which
// keeps us clear of AGPL source-release duties for our own agent code
// (confirm with a lawyer before selling).
//
// The CLI flags used here (--get-id, --password) need admin/root and
// should be re-checked against the RustDesk version you ship.
package rustdesk

import (
	"context"
	"crypto/rand"
	"fmt"
	"math/big"
	"os/exec"
	"runtime"
	"strings"
	"time"
)

type Controller struct {
	Binary string
	run    func(ctx context.Context, name string, args ...string) ([]byte, error)
}

func New(binary string) *Controller {
	if binary == "" {
		binary = DefaultBinary(runtime.GOOS)
	}
	return &Controller{Binary: binary, run: func(ctx context.Context, name string, args ...string) ([]byte, error) {
		return exec.CommandContext(ctx, name, args...).CombinedOutput()
	}}
}

func DefaultBinary(goos string) string {
	switch goos {
	case "windows":
		return `C:\Program Files\RustDesk\rustdesk.exe`
	case "darwin":
		return "/Applications/RustDesk.app/Contents/MacOS/RustDesk"
	default:
		return "rustdesk"
	}
}

// ID returns this machine's RustDesk ID.
func (c *Controller) ID(ctx context.Context) (string, error) {
	out, err := c.exec(ctx, "--get-id")
	return strings.TrimSpace(out), err
}

// StartSession sets a fresh random password for one remote session and
// returns it. Call EndSession when the session finishes or times out.
func (c *Controller) StartSession(ctx context.Context) (string, error) {
	pw, err := OTP(10)
	if err != nil {
		return "", err
	}
	if _, err := c.exec(ctx, "--password", pw); err != nil {
		return "", err
	}
	return pw, nil
}

// EndSession rotates the password to an unknown value so the last one
// can never be reused.
func (c *Controller) EndSession(ctx context.Context) error {
	pw, err := OTP(24)
	if err != nil {
		return err
	}
	_, err = c.exec(ctx, "--password", pw)
	return err
}

func (c *Controller) exec(ctx context.Context, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	out, err := c.run(ctx, c.Binary, args...)
	if err != nil {
		return "", fmt.Errorf("rustdesk %s: %w: %s", args[0], err, strings.TrimSpace(string(out)))
	}
	return string(out), nil
}

// OTP returns n random characters without look-alikes (0/O, 1/l/I).
func OTP(n int) (string, error) {
	const alphabet = "abcdefghjkmnpqrstuvwxyzABCDEFGHJKMNPQRSTUVWXYZ23456789"
	b := make([]byte, n)
	for i := range b {
		k, err := rand.Int(rand.Reader, big.NewInt(int64(len(alphabet))))
		if err != nil {
			return "", err
		}
		b[i] = alphabet[k.Int64()]
	}
	return string(b), nil
}
