// Package patch reads the OS update state (pending updates, security
// updates, last install, reboot pending).
//
// The OS-specific runners live in patch_windows.go / patch_darwin.go; the
// parsers here are plain Go so they are unit-tested on any OS.
package patch

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/brambroza/helpdesk-agent/client/internal/model"
)

// Checker is what the agent loop calls. Native (per-OS file) implements it.
type Checker interface {
	Check(ctx context.Context) (model.PatchStatus, error)
}

func timeoutOr(d, def time.Duration) time.Duration {
	if d > 0 {
		return d
	}
	return def
}

// ---------- Windows ----------

// windowsScript asks the Windows Update API for pending updates and prints
// one JSON object. Security = an update with an MSRC severity.
const windowsScript = `$ErrorActionPreference = 'Stop'
$s = New-Object -ComObject Microsoft.Update.Session
$r = $s.CreateUpdateSearcher().Search("IsInstalled=0 and Type='Software' and IsHidden=0")
$sec = @($r.Updates | Where-Object { $_.MsrcSeverity }).Count
$last = Get-CimInstance Win32_QuickFixEngineering | Where-Object { $_.InstalledOn } | Sort-Object InstalledOn -Descending | Select-Object -First 1
$cv = Get-ItemProperty 'HKLM:\SOFTWARE\Microsoft\Windows NT\CurrentVersion'
$reboot = (Test-Path 'HKLM:\SOFTWARE\Microsoft\Windows\CurrentVersion\WindowsUpdate\Auto Update\RebootRequired') -or (Test-Path 'HKLM:\SOFTWARE\Microsoft\Windows\CurrentVersion\Component Based Servicing\RebootPending')
[pscustomobject]@{
  os_name = (Get-CimInstance Win32_OperatingSystem).Caption
  os_build = "$($cv.CurrentBuild).$($cv.UBR)"
  pending = $r.Updates.Count
  security_pending = $sec
  last_installed = if ($last) { $last.InstalledOn.ToString('yyyy-MM-dd') } else { '' }
  reboot_required = [bool]$reboot
} | ConvertTo-Json -Compress`

type winOut struct {
	OSName          string `json:"os_name"`
	OSBuild         string `json:"os_build"`
	Pending         int    `json:"pending"`
	SecurityPending int    `json:"security_pending"`
	LastInstalled   string `json:"last_installed"`
	RebootRequired  bool   `json:"reboot_required"`
}

// ParseWindows turns the script's JSON into a PatchStatus.
func ParseWindows(out []byte, now time.Time) (model.PatchStatus, error) {
	var w winOut
	if err := json.Unmarshal(out, &w); err != nil {
		return model.PatchStatus{}, fmt.Errorf("parse windows update output: %w", err)
	}
	p := model.PatchStatus{CheckedAt: now, OSName: w.OSName, OSBuild: w.OSBuild, Pending: w.Pending, SecurityPending: w.SecurityPending, RebootRequired: w.RebootRequired}
	if w.LastInstalled != "" {
		if t, err := time.ParseInLocation("2006-01-02", w.LastInstalled, time.Local); err == nil {
			p.LastInstalled = t
		}
	}
	return p, nil
}

// ---------- macOS ----------

// softwareupdate --list prints, per update:
//
//   - Label: macOS Sequoia 15.2-24C101
//     Title: macOS Sequoia 15.2, Version: 15.2, Size: 3G, Recommended: YES, Action: restart,
var (
	reLabel = regexp.MustCompile(`^\s*\*\s*Label:\s*(.+)$`)
	reTitle = regexp.MustCompile(`^\s*Title:\s*(.+)$`)
)

// ParseMacList counts pending updates. Security = title mentions security
// (Rapid Security Response, Background Security Improvement, Security
// Update) or it is a macOS update, which always carries security fixes.
// Reboot = any pending update with "Action: restart".
func ParseMacList(out string) (pending, security int, restart bool) {
	sc := bufio.NewScanner(strings.NewReader(out))
	for sc.Scan() {
		line := sc.Text()
		if reLabel.MatchString(line) {
			pending++
			continue
		}
		if m := reTitle.FindStringSubmatch(line); m != nil {
			t := strings.ToLower(m[1])
			if strings.Contains(t, "security") || strings.HasPrefix(t, "macos") {
				security++
			}
			if strings.Contains(t, "action: restart") {
				restart = true
			}
		}
	}
	return
}

// softwareupdate --history prints rows ending with a date like
// "12/03/2026, 10:15:42".
var reHistDate = regexp.MustCompile(`(\d{2}/\d{2}/\d{4}),\s*\d{2}:\d{2}:\d{2}`)

// ParseMacHistory returns the newest install date in the history output.
func ParseMacHistory(out string) time.Time {
	var newest time.Time
	for _, m := range reHistDate.FindAllStringSubmatch(out, -1) {
		if t, err := time.ParseInLocation("01/02/2006", m[1], time.Local); err == nil && t.After(newest) {
			newest = t
		}
	}
	return newest
}
