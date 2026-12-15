package zabbix

import (
	"context"
	"encoding/json"
	"net"
	"testing"
	"time"

	"github.com/brambroza/helpdesk-agent/client/internal/model"
)

// fakeServer accepts one connection, records the request and answers with info.
func fakeServer(t *testing.T, info string) (addr string, got chan request) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	got = make(chan request, 1)
	go func() {
		c, err := ln.Accept()
		if err != nil {
			return
		}
		defer c.Close()
		p, err := ReadFrame(c)
		if err != nil {
			t.Error(err)
			return
		}
		var r request
		_ = json.Unmarshal(p, &r)
		got <- r
		resp, _ := json.Marshal(response{Response: "success", Info: info})
		_, _ = c.Write(Frame(resp))
	}()
	return ln.Addr().String(), got
}

func TestPushMetrics(t *testing.T) {
	addr, got := fakeServer(t, "processed: 8; failed: 0; total: 8; seconds spent: 0.000055")
	s := New(addr, "ACC-PC-014", 2*time.Second)
	snap := model.Snapshot{Time: time.Unix(1700000000, 0), AgentVersion: "0.1.0", CPUPercent: 12.5, DiskPercent: 88, UptimeSec: 3600, RemoteActive: true}
	if err := s.PushMetrics(context.Background(), snap); err != nil {
		t.Fatal(err)
	}
	r := <-got
	if r.Request != "sender data" || len(r.Data) != 8 {
		t.Fatalf("bad request: %+v", r)
	}
	want := map[string]string{KeyDisk: "88.00", KeyRemoteActive: "1", KeyHeartbeat: "1700000000"}
	for _, it := range r.Data {
		if it.Host != "ACC-PC-014" {
			t.Errorf("host = %q", it.Host)
		}
		if v, ok := want[it.Key]; ok && v != it.Value {
			t.Errorf("%s = %q, want %q", it.Key, it.Value, v)
		}
	}
}

func TestPushMetricsReportsFailedItems(t *testing.T) {
	addr, _ := fakeServer(t, "processed: 0; failed: 8; total: 8; seconds spent: 0.000020")
	err := New(addr, "unknown-host", time.Second).PushMetrics(context.Background(), model.Snapshot{Time: time.Now()})
	if err == nil {
		t.Fatal("want error when items fail")
	}
}

func TestFrameRoundTrip(t *testing.T) {
	f := Frame([]byte(`{"a":1}`))
	if string(f[:5]) != "ZBXD\x01" || f[5] != 7 {
		t.Fatalf("bad header % x", f[:13])
	}
}

func TestPushPatch(t *testing.T) {
	addr, got := fakeServer(t, "processed: 7; failed: 0; total: 7; seconds spent: 0.000030")
	now := time.Date(2026, 12, 15, 9, 0, 0, 0, time.UTC)
	p := model.PatchStatus{CheckedAt: now, OSName: "Microsoft Windows 10 Pro", Pending: 3, SecurityPending: 1, LastInstalled: now.AddDate(0, 0, -40), RebootRequired: true}
	if err := New(addr, "PC-1", time.Second).PushPatch(context.Background(), p); err != nil {
		t.Fatal(err)
	}
	want := map[string]string{KeyPatchSecurity: "1", KeyPatchDays: "40", KeyPatchReboot: "1", KeyOSName: "Microsoft Windows 10 Pro"}
	for _, it := range (<-got).Data {
		if v, ok := want[it.Key]; ok && v != it.Value {
			t.Errorf("%s = %q, want %q", it.Key, it.Value, v)
		}
	}
}
