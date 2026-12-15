package wazuh

import (
	"bufio"
	"context"
	"encoding/json"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/brambroza/helpdesk-agent/client/internal/model"
)

var ev = model.Event{Time: time.Date(2026, 12, 15, 8, 41, 0, 0, time.UTC), Type: model.EventRemoteAccepted, TenantID: "t1", Device: "ACC-PC-014", Severity: "warning", Message: "remote accepted"}

func TestFileSinkWritesJSONLines(t *testing.T) {
	p := filepath.Join(t.TempDir(), "logs", "events.json")
	f := &FileSink{Path: p}
	for i := 0; i < 2; i++ {
		if err := f.PushEvent(context.Background(), ev); err != nil {
			t.Fatal(err)
		}
	}
	fh, _ := os.Open(p)
	defer fh.Close()
	n := 0
	sc := bufio.NewScanner(fh)
	for sc.Scan() {
		var m map[string]any
		if err := json.Unmarshal(sc.Bytes(), &m); err != nil {
			t.Fatal(err)
		}
		if m["source"] != Source || m["event"] != model.EventRemoteAccepted {
			t.Fatalf("bad line: %v", m)
		}
		n++
	}
	if n != 2 {
		t.Fatalf("lines = %d", n)
	}
}

func TestSyslogSinkUDP(t *testing.T) {
	pc, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer pc.Close()
	s := &SyslogSink{Addr: pc.LocalAddr().String(), Proto: "udp", Hostname: "ACC-PC-014"}
	if err := s.PushEvent(context.Background(), ev); err != nil {
		t.Fatal(err)
	}
	buf := make([]byte, 4096)
	_ = pc.SetReadDeadline(time.Now().Add(2 * time.Second))
	n, _, err := pc.ReadFrom(buf)
	if err != nil {
		t.Fatal(err)
	}
	got := string(buf[:n])
	if !strings.HasPrefix(got, "<12>Dec 15 08:41:00 ACC-PC-014 helpdesk-agent: {") {
		t.Fatalf("bad syslog line: %s", got)
	}
}
