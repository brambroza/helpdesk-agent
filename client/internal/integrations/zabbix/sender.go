// Package zabbix pushes values to Zabbix trapper items using the Zabbix
// sender protocol (same wire format as zabbix_sender), so no zabbix_agent
// needs to be installed on the endpoint.
//
// The host and its trapper items must exist in Zabbix first: import
// deploy/zabbix/helpdesk_agent_template.yaml and link it to the host.
package zabbix

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"regexp"
	"strconv"
	"time"

	"github.com/brambroza/helpdesk-agent/client/internal/model"
)

// Item keys, kept in sync with the template.
const (
	KeyHeartbeat    = "helpdesk.heartbeat"
	KeyVersion      = "helpdesk.agent.version"
	KeyCPU          = "helpdesk.cpu.pused"
	KeyMem          = "helpdesk.mem.pused"
	KeyDisk         = "helpdesk.disk.system.pused"
	KeyDiskFree     = "helpdesk.disk.system.free_gb"
	KeyUptime       = "helpdesk.uptime"
	KeyRemoteActive = "helpdesk.remote.active"
	KeyEvent        = "helpdesk.event"

	KeyPatchChecked  = "helpdesk.patch.checked"
	KeyPatchPending  = "helpdesk.patch.pending"
	KeyPatchSecurity = "helpdesk.patch.security_pending"
	KeyPatchDays     = "helpdesk.patch.last_installed_days"
	KeyPatchReboot   = "helpdesk.patch.reboot_required"
	KeyOSName        = "helpdesk.os.name"
	KeyOSBuild       = "helpdesk.os.build"
)

const maxPayload = 128 << 20

type Item struct {
	Host  string `json:"host"`
	Key   string `json:"key"`
	Value string `json:"value"`
	Clock int64  `json:"clock,omitempty"`
}

type request struct {
	Request string `json:"request"`
	Data    []Item `json:"data"`
	Clock   int64  `json:"clock"`
}

type response struct {
	Response string `json:"response"`
	Info     string `json:"info"`
}

// Result is the server's summary, parsed from "processed: N; failed: N; ...".
type Result struct {
	Processed, Failed, Total int
	Info                     string
}

type Sender struct {
	Server  string // host:port
	Host    string // Zabbix host name
	Timeout time.Duration
	Dial    func(ctx context.Context, network, addr string) (net.Conn, error) // nil = net.Dialer; tsnet can plug in here
}

func New(server, host string, timeout time.Duration) *Sender {
	return &Sender{Server: server, Host: host, Timeout: timeout}
}

func (s *Sender) Name() string { return "zabbix" }

// PushMetrics sends one Snapshot as trapper values.
func (s *Sender) PushMetrics(ctx context.Context, snap model.Snapshot) error {
	clock := snap.Time.Unix()
	remote := "0"
	if snap.RemoteActive {
		remote = "1"
	}
	items := []Item{
		{Key: KeyHeartbeat, Value: strconv.FormatInt(clock, 10)},
		{Key: KeyVersion, Value: snap.AgentVersion},
		{Key: KeyCPU, Value: f2(snap.CPUPercent)},
		{Key: KeyMem, Value: f2(snap.MemPercent)},
		{Key: KeyDisk, Value: f2(snap.DiskPercent)},
		{Key: KeyDiskFree, Value: f2(snap.DiskFreeGB)},
		{Key: KeyUptime, Value: strconv.FormatUint(snap.UptimeSec, 10)},
		{Key: KeyRemoteActive, Value: remote},
	}
	for i := range items {
		items[i].Host, items[i].Clock = s.Host, clock
	}
	res, err := s.Send(ctx, items)
	if err != nil {
		return err
	}
	if res.Failed > 0 {
		return fmt.Errorf("zabbix: %d of %d items failed (check host %q and template link): %s", res.Failed, res.Total, s.Host, res.Info)
	}
	return nil
}

// PushPatch sends the OS update state. last_installed_days is -1 when unknown.
func (s *Sender) PushPatch(ctx context.Context, p model.PatchStatus) error {
	clock := p.CheckedAt.Unix()
	reboot := "0"
	if p.RebootRequired {
		reboot = "1"
	}
	items := []Item{
		{Key: KeyPatchChecked, Value: strconv.FormatInt(clock, 10)},
		{Key: KeyPatchPending, Value: strconv.Itoa(p.Pending)},
		{Key: KeyPatchSecurity, Value: strconv.Itoa(p.SecurityPending)},
		{Key: KeyPatchDays, Value: strconv.Itoa(p.DaysSinceInstall(p.CheckedAt))},
		{Key: KeyPatchReboot, Value: reboot},
		{Key: KeyOSName, Value: p.OSName},
		{Key: KeyOSBuild, Value: p.OSBuild},
	}
	for i := range items {
		items[i].Host, items[i].Clock = s.Host, clock
	}
	res, err := s.Send(ctx, items)
	if err != nil {
		return err
	}
	if res.Failed > 0 {
		return fmt.Errorf("zabbix: %d of %d patch items failed (re-import the template?): %s", res.Failed, res.Total, res.Info)
	}
	return nil
}

// PushEvent writes the event JSON into the helpdesk.event text item.
func (s *Sender) PushEvent(ctx context.Context, e model.Event) error {
	b, err := json.Marshal(e)
	if err != nil {
		return err
	}
	res, err := s.Send(ctx, []Item{{Host: s.Host, Key: KeyEvent, Value: string(b), Clock: e.Time.Unix()}})
	if err != nil {
		return err
	}
	if res.Failed > 0 {
		return fmt.Errorf("zabbix: event rejected: %s", res.Info)
	}
	return nil
}

// Send sends items in one request and returns the server's result.
func (s *Sender) Send(ctx context.Context, items []Item) (Result, error) {
	body, err := json.Marshal(request{Request: "sender data", Data: items, Clock: time.Now().Unix()})
	if err != nil {
		return Result{}, err
	}
	timeout := s.Timeout
	if timeout <= 0 {
		timeout = 5 * time.Second
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	dial := s.Dial
	if dial == nil {
		dial = (&net.Dialer{}).DialContext
	}
	conn, err := dial(ctx, "tcp", s.Server)
	if err != nil {
		return Result{}, fmt.Errorf("zabbix dial %s: %w", s.Server, err)
	}
	defer conn.Close()
	if dl, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(dl)
	}

	if _, err := conn.Write(Frame(body)); err != nil {
		return Result{}, fmt.Errorf("zabbix write: %w", err)
	}
	payload, err := ReadFrame(conn)
	if err != nil {
		return Result{}, fmt.Errorf("zabbix read: %w", err)
	}
	var r response
	if err := json.Unmarshal(payload, &r); err != nil {
		return Result{}, fmt.Errorf("zabbix response: %w", err)
	}
	if r.Response != "success" {
		return Result{Info: r.Info}, fmt.Errorf("zabbix: response %q: %s", r.Response, r.Info)
	}
	return parseInfo(r.Info), nil
}

// Frame wraps payload in the ZBXD header: "ZBXD", flags 0x01, uint32 LE
// length, uint32 reserved.
func Frame(payload []byte) []byte {
	out := make([]byte, 13+len(payload))
	copy(out, "ZBXD\x01")
	binary.LittleEndian.PutUint32(out[5:9], uint32(len(payload)))
	copy(out[13:], payload)
	return out
}

// ReadFrame reads one ZBXD frame and returns its payload.
func ReadFrame(r io.Reader) ([]byte, error) {
	hdr := make([]byte, 13)
	if _, err := io.ReadFull(r, hdr); err != nil {
		return nil, err
	}
	if string(hdr[:4]) != "ZBXD" {
		return nil, errors.New("bad header")
	}
	if hdr[4]&0x02 != 0 {
		return nil, errors.New("compressed responses are not supported")
	}
	n := binary.LittleEndian.Uint32(hdr[5:9])
	if n > maxPayload {
		return nil, fmt.Errorf("payload too large: %d", n)
	}
	buf := make([]byte, n)
	_, err := io.ReadFull(r, buf)
	return buf, err
}

var infoRe = regexp.MustCompile(`processed:\s*(\d+);\s*failed:\s*(\d+);\s*total:\s*(\d+)`)

func parseInfo(info string) Result {
	res := Result{Info: info}
	if m := infoRe.FindStringSubmatch(info); m != nil {
		res.Processed, _ = strconv.Atoi(m[1])
		res.Failed, _ = strconv.Atoi(m[2])
		res.Total, _ = strconv.Atoi(m[3])
	}
	return res
}

func f2(v float64) string { return strconv.FormatFloat(v, 'f', 2, 64) }
