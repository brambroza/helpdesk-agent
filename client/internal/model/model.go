// Package model holds the data types shared by the collector, the agent loop
// and every sink (Zabbix, Wazuh, backend).
package model

import "time"

// Snapshot is one point-in-time reading of the machine.
type Snapshot struct {
	Time         time.Time `json:"time"`
	Hostname     string    `json:"hostname"`
	OS           string    `json:"os"`         // "windows" | "darwin"
	OSVersion    string    `json:"os_version"` // e.g. "Windows 11 Pro 24H2"
	AgentVersion string    `json:"agent_version"`
	CPUPercent   float64   `json:"cpu_pused"`
	MemPercent   float64   `json:"mem_pused"`
	DiskPercent  float64   `json:"disk_system_pused"` // system drive (C: or /)
	DiskFreeGB   float64   `json:"disk_system_free_gb"`
	UptimeSec    uint64    `json:"uptime_sec"`
	LANIPs       []string  `json:"lan_ips"`
	TailnetIP    string    `json:"tailnet_ip"`
	RemoteActive bool      `json:"remote_active"`
}

// Event is something that happened (ticket created, remote started, ...).
// It goes to Wazuh as a JSON log line and to Zabbix as a text item.
type Event struct {
	Time     time.Time         `json:"time"`
	Type     string            `json:"event"` // see the Event* constants
	TenantID string            `json:"tenant_id"`
	Device   string            `json:"device"`
	Severity string            `json:"severity"` // info | warning | high
	Message  string            `json:"message"`
	Fields   map[string]string `json:"fields,omitempty"`
}

const (
	EventTicketCreated  = "ticket.created"
	EventRemoteRequest  = "remote.requested"
	EventRemoteAccepted = "remote.accepted"
	EventRemoteDenied   = "remote.denied"
	EventRemoteEnded    = "remote.ended"
	EventAgentStarted   = "agent.started"
)

// PatchStatus is the OS update state of the machine. Checked every few
// hours (slow and needs internet), not every metrics tick.
type PatchStatus struct {
	CheckedAt       time.Time `json:"checked_at"`
	OSName          string    `json:"os_name"`  // e.g. "Microsoft Windows 11 Pro"
	OSBuild         string    `json:"os_build"` // e.g. "26100.2605" or "15.2 (24C101)"
	Pending         int       `json:"pending"`
	SecurityPending int       `json:"security_pending"`
	LastInstalled   time.Time `json:"last_installed"` // zero = unknown
	RebootRequired  bool      `json:"reboot_required"`
}

// DaysSinceInstall returns -1 when the last install date is unknown.
func (p PatchStatus) DaysSinceInstall(now time.Time) int {
	if p.LastInstalled.IsZero() {
		return -1
	}
	return int(now.Sub(p.LastInstalled).Hours() / 24)
}
