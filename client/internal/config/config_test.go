package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestExampleConfigLoads(t *testing.T) {
	c, err := Load(filepath.Join("..", "..", "config.example.json"))
	if err != nil {
		t.Fatal(err)
	}
	if c.Zabbix.Host == "" || c.Tailnet.Hostname == "" || c.RustDesk.LocalPort != 21118 {
		t.Fatalf("defaults not applied: %+v", c)
	}
}

func TestValidateCatchesMissingFields(t *testing.T) {
	p := filepath.Join(t.TempDir(), "c.json")
	_ = os.WriteFile(p, []byte(`{"zabbix":{"enabled":true},"wazuh":{"enabled":true,"mode":"syslog"}}`), 0o600)
	if _, err := Load(p); err == nil {
		t.Fatal("want validation error")
	}
}
