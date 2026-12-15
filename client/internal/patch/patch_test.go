package patch

import (
	"testing"
	"time"
)

func TestParseWindows(t *testing.T) {
	out := []byte(`{"os_name":"Microsoft Windows 11 Pro","os_build":"26100.2605","pending":4,"security_pending":2,"last_installed":"2026-11-12","reboot_required":true}`)
	now := time.Date(2026, 12, 15, 9, 0, 0, 0, time.Local)
	p, err := ParseWindows(out, now)
	if err != nil {
		t.Fatal(err)
	}
	if p.Pending != 4 || p.SecurityPending != 2 || !p.RebootRequired || p.OSBuild != "26100.2605" {
		t.Fatalf("%+v", p)
	}
	if d := p.DaysSinceInstall(now); d != 33 {
		t.Fatalf("days = %d", d)
	}
}

func TestParseWindowsUnknownInstallDate(t *testing.T) {
	p, err := ParseWindows([]byte(`{"pending":0,"security_pending":0,"last_installed":"","reboot_required":false}`), time.Now())
	if err != nil || p.DaysSinceInstall(time.Now()) != -1 {
		t.Fatalf("%+v %v", p, err)
	}
}

func TestParseMacList(t *testing.T) {
	out := `Software Update Tool

Finding available software
Software Update found the following new or updated software:
* Label: macOS Sequoia 15.2-24C101
	Title: macOS Sequoia 15.2, Version: 15.2, Size: 3092054KiB, Recommended: YES, Action: restart,
* Label: Safari18.2VenturaAuto-18.2
	Title: Safari, Version: 18.2, Size: 156798KiB, Recommended: YES,
* Label: Background Security Improvement 15.2 (a)
	Title: Background Security Improvement, Version: 15.2 (a), Size: 9000KiB, Recommended: YES,
`
	pending, sec, restart := ParseMacList(out)
	if pending != 3 || sec != 2 || !restart {
		t.Fatalf("pending=%d sec=%d restart=%v", pending, sec, restart)
	}
	if p, s, r := ParseMacList("Software Update Tool\n\nFinding available software\nNo new software available.\n"); p != 0 || s != 0 || r {
		t.Fatal("up-to-date output should be zero")
	}
}

func TestParseMacHistory(t *testing.T) {
	out := `Display Name                                       Version    Date
------------                                       -------    ----
macOS Sequoia 15.1.1                               15.1.1     11/20/2026, 09:12:03
XProtectPlistConfigData                            5285       12/03/2026, 10:15:42
`
	got := ParseMacHistory(out)
	if got.Format("2006-01-02") != "2026-12-03" {
		t.Fatalf("got %v", got)
	}
}
