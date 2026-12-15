//go:build windows

package patch

import (
	"context"
	"os/exec"
	"time"

	"github.com/brambroza/helpdesk-agent/client/internal/model"
)

type Native struct{ Timeout time.Duration }

func (n Native) Check(ctx context.Context) (model.PatchStatus, error) {
	ctx, cancel := context.WithTimeout(ctx, timeoutOr(n.Timeout, 10*time.Minute))
	defer cancel()
	out, err := exec.CommandContext(ctx, "powershell.exe", "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-Command", windowsScript).Output()
	if err != nil {
		return model.PatchStatus{}, err
	}
	return ParseWindows(out, time.Now())
}
