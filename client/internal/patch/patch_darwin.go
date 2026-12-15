//go:build darwin

package patch

import (
	"context"
	"os/exec"
	"strings"
	"time"

	"github.com/brambroza/helpdesk-agent/client/internal/model"
)

type Native struct{ Timeout time.Duration }

func (n Native) Check(ctx context.Context) (model.PatchStatus, error) {
	ctx, cancel := context.WithTimeout(ctx, timeoutOr(n.Timeout, 10*time.Minute))
	defer cancel()
	// --list exits 0 and prints "No new software available." when up to date.
	list, err := exec.CommandContext(ctx, "/usr/sbin/softwareupdate", "--list").CombinedOutput()
	if err != nil {
		return model.PatchStatus{}, err
	}
	p := model.PatchStatus{CheckedAt: time.Now(), OSName: "macOS"}
	p.Pending, p.SecurityPending, p.RebootRequired = ParseMacList(string(list))
	if hist, err := exec.CommandContext(ctx, "/usr/sbin/softwareupdate", "--history").Output(); err == nil {
		p.LastInstalled = ParseMacHistory(string(hist))
	}
	ver, _ := exec.CommandContext(ctx, "/usr/bin/sw_vers", "-productVersion").Output()
	build, _ := exec.CommandContext(ctx, "/usr/bin/sw_vers", "-buildVersion").Output()
	p.OSName = "macOS " + strings.TrimSpace(string(ver))
	p.OSBuild = strings.TrimSpace(string(ver)) + " (" + strings.TrimSpace(string(build)) + ")"
	return p, nil
}
