// Package wazuh sends agent events to Wazuh as JSON.
//
// Two modes:
//   - file   (recommended): append JSON lines to a file that the wazuh-agent
//     on the same machine reads with <log_format>json</log_format>.
//   - syslog: send to the Wazuh manager's <remote> syslog listener.
//
// Rules for these events: deploy/wazuh/helpdesk_rules.xml.
package wazuh

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/brambroza/helpdesk-agent/client/internal/model"
)

// Source is the "source" field every line carries; the rules match on it.
const Source = "helpdesk-agent"

type line struct {
	Source string `json:"source"`
	model.Event
}

func encode(e model.Event) ([]byte, error) { return json.Marshal(line{Source: Source, Event: e}) }

// FileSink appends one JSON object per line.
type FileSink struct {
	Path string
	mu   sync.Mutex
}

func (f *FileSink) Name() string { return "wazuh-file" }

func (f *FileSink) PushMetrics(context.Context, model.Snapshot) error { return nil }

func (f *FileSink) PushEvent(_ context.Context, e model.Event) error {
	b, err := encode(e)
	if err != nil {
		return err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := os.MkdirAll(filepath.Dir(f.Path), 0o750); err != nil {
		return err
	}
	fh, err := os.OpenFile(f.Path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o640)
	if err != nil {
		return err
	}
	defer fh.Close()
	_, err = fh.Write(append(b, '\n'))
	return err
}

// SyslogSink sends RFC 3164 messages: "<PRI>Mmm dd hh:mm:ss host helpdesk-agent: {json}".
// Wazuh's pre-decoder takes the program name, and its JSON decoder reads the rest.
type SyslogSink struct {
	Addr     string // host:514
	Proto    string // udp | tcp
	Hostname string
	Dial     func(ctx context.Context, network, addr string) (net.Conn, error)
}

func (s *SyslogSink) Name() string { return "wazuh-syslog" }

func (s *SyslogSink) PushMetrics(context.Context, model.Snapshot) error { return nil }

func (s *SyslogSink) PushEvent(ctx context.Context, e model.Event) error {
	msg, err := s.Format(e)
	if err != nil {
		return err
	}
	dial := s.Dial
	if dial == nil {
		dial = (&net.Dialer{Timeout: 5 * time.Second}).DialContext
	}
	conn, err := dial(ctx, s.Proto, s.Addr)
	if err != nil {
		return fmt.Errorf("wazuh dial %s/%s: %w", s.Proto, s.Addr, err)
	}
	defer conn.Close()
	_ = conn.SetWriteDeadline(time.Now().Add(5 * time.Second))
	if s.Proto == "tcp" {
		msg = append(msg, '\n') // newline-framed for TCP syslog
	}
	_, err = conn.Write(msg)
	return err
}

// Format builds the syslog line. Facility user(1); severity from the event.
func (s *SyslogSink) Format(e model.Event) ([]byte, error) {
	b, err := encode(e)
	if err != nil {
		return nil, err
	}
	sev := 6 // info
	switch e.Severity {
	case "warning":
		sev = 4
	case "high":
		sev = 3
	}
	t := e.Time
	if t.IsZero() {
		t = time.Now()
	}
	return []byte(fmt.Sprintf("<%d>%s %s %s: %s", 1*8+sev, t.Format(time.Stamp), s.Hostname, Source, b)), nil
}
