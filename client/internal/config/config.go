// Package config loads the agent configuration (JSON file).
package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"time"
)

type Config struct {
	TenantID        string `json:"tenant_id"`
	DeviceName      string `json:"device_name"` // empty = OS hostname
	BackendURL      string `json:"backend_url"`
	IntervalSeconds int    `json:"interval_seconds"`
	// PatchIntervalHours: how often to check OS updates (0 = 6h, -1 = off).
	PatchIntervalHours int `json:"patch_interval_hours"`

	Tailnet  Tailnet  `json:"tailnet"`
	RustDesk RustDesk `json:"rustdesk"`
	Zabbix   Zabbix   `json:"zabbix"`
	Wazuh    Wazuh    `json:"wazuh"`
}

type Tailnet struct {
	Enabled bool `json:"enabled"`
	// ControlURL: empty = Tailscale SaaS. Set to the Headscale URL to move
	// to self-hosted later without a code change.
	ControlURL string `json:"control_url"`
	// AuthKey is only needed for the first join; tsnet keeps its own state
	// in StateDir afterwards. TODO: read it from DPAPI / Keychain, not here.
	AuthKey  string `json:"auth_key"`
	StateDir string `json:"state_dir"`
	Hostname string `json:"hostname"`
}

type RustDesk struct {
	Enabled bool   `json:"enabled"`
	Binary  string `json:"binary"` // empty = default install path per OS
	// LocalPort is where RustDesk listens for direct-IP connections.
	LocalPort int `json:"local_port"`
}

type Zabbix struct {
	Enabled bool `json:"enabled"`
	// Server is the Zabbix server/proxy trapper address, host:port (10051).
	Server string `json:"server"`
	// Host must match the host name configured in Zabbix exactly.
	Host           string `json:"host"`
	TimeoutSeconds int    `json:"timeout_seconds"`
}

type Wazuh struct {
	Enabled bool `json:"enabled"`
	// Mode "file": write JSON lines that the local wazuh-agent reads
	// (<localfile><log_format>json</log_format>). Recommended.
	// Mode "syslog": send straight to the Wazuh manager's syslog listener.
	Mode        string `json:"mode"`
	FilePath    string `json:"file_path"`
	SyslogAddr  string `json:"syslog_addr"`  // host:514
	SyslogProto string `json:"syslog_proto"` // udp | tcp
}

func (c Config) PatchInterval() time.Duration {
	if c.PatchIntervalHours == 0 {
		return 6 * time.Hour
	}
	return time.Duration(c.PatchIntervalHours) * time.Hour
}

func (c Config) Interval() time.Duration {
	return time.Duration(c.IntervalSeconds) * time.Second
}

// Load reads path, applies defaults and validates.
func Load(path string) (Config, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return Config{}, err
	}
	var c Config
	if err := json.Unmarshal(b, &c); err != nil {
		return Config{}, fmt.Errorf("parse %s: %w", path, err)
	}
	c.applyDefaults()
	return c, c.Validate()
}

func (c *Config) applyDefaults() {
	if c.DeviceName == "" {
		c.DeviceName, _ = os.Hostname()
	}
	if c.IntervalSeconds <= 0 {
		c.IntervalSeconds = 60
	}
	if c.Tailnet.Hostname == "" {
		c.Tailnet.Hostname = c.DeviceName
	}
	if c.RustDesk.LocalPort == 0 {
		c.RustDesk.LocalPort = 21118
	}
	if c.Zabbix.Host == "" {
		c.Zabbix.Host = c.DeviceName
	}
	if c.Zabbix.TimeoutSeconds <= 0 {
		c.Zabbix.TimeoutSeconds = 5
	}
	if c.Wazuh.Mode == "" {
		c.Wazuh.Mode = "file"
	}
	if c.Wazuh.SyslogProto == "" {
		c.Wazuh.SyslogProto = "udp"
	}
}

func (c Config) Validate() error {
	var errs []error
	if c.TenantID == "" {
		errs = append(errs, errors.New("tenant_id is required"))
	}
	if c.Zabbix.Enabled && c.Zabbix.Server == "" {
		errs = append(errs, errors.New("zabbix.server is required when zabbix is enabled"))
	}
	if c.Wazuh.Enabled {
		switch c.Wazuh.Mode {
		case "file":
			if c.Wazuh.FilePath == "" {
				errs = append(errs, errors.New("wazuh.file_path is required in file mode"))
			}
		case "syslog":
			if c.Wazuh.SyslogAddr == "" {
				errs = append(errs, errors.New("wazuh.syslog_addr is required in syslog mode"))
			}
		default:
			errs = append(errs, fmt.Errorf("wazuh.mode %q: want file or syslog", c.Wazuh.Mode))
		}
	}
	return errors.Join(errs...)
}
