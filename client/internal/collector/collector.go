// Package collector reads machine health with gopsutil (Windows + macOS).
package collector

import (
	"context"
	"net"
	"runtime"
	"strings"
	"time"

	"github.com/shirou/gopsutil/v4/cpu"
	"github.com/shirou/gopsutil/v4/disk"
	"github.com/shirou/gopsutil/v4/host"
	"github.com/shirou/gopsutil/v4/mem"

	"github.com/brambroza/helpdesk-agent/client/internal/model"
)

type Collector struct {
	AgentVersion string
	TailnetIP    func() string // nil when tailnet is off
	RemoteActive func() bool
}

func (c *Collector) Collect(ctx context.Context) (model.Snapshot, error) {
	s := model.Snapshot{Time: time.Now(), OS: runtime.GOOS, AgentVersion: c.AgentVersion}

	if hi, err := host.InfoWithContext(ctx); err == nil {
		s.Hostname = hi.Hostname
		s.UptimeSec = hi.Uptime
		s.OSVersion = strings.TrimSpace(hi.Platform + " " + hi.PlatformVersion)
	}
	if p, err := cpu.PercentWithContext(ctx, time.Second, false); err == nil && len(p) > 0 {
		s.CPUPercent = p[0]
	}
	if vm, err := mem.VirtualMemoryWithContext(ctx); err == nil {
		s.MemPercent = vm.UsedPercent
	}
	if du, err := disk.UsageWithContext(ctx, systemDrive()); err == nil {
		s.DiskPercent = du.UsedPercent
		s.DiskFreeGB = float64(du.Free) / (1 << 30)
	}
	s.LANIPs = lanIPs()
	if c.TailnetIP != nil {
		s.TailnetIP = c.TailnetIP()
	}
	if c.RemoteActive != nil {
		s.RemoteActive = c.RemoteActive()
	}
	return s, nil
}

func systemDrive() string {
	if runtime.GOOS == "windows" {
		return `C:\`
	}
	return "/"
}

// lanIPs lists private IPv4 addresses, skipping loopback and the tailnet range.
func lanIPs() []string {
	var out []string
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		return nil
	}
	_, cgnat, _ := net.ParseCIDR("100.64.0.0/10")
	for _, a := range addrs {
		ipn, ok := a.(*net.IPNet)
		if !ok || ipn.IP.To4() == nil || ipn.IP.IsLoopback() || cgnat.Contains(ipn.IP) {
			continue
		}
		out = append(out, ipn.IP.String())
	}
	return out
}
