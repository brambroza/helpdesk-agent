// Package tailnet embeds Tailscale (tsnet) in the agent, so users do not
// install the Tailscale client. Works with Tailscale SaaS or Headscale
// (set ControlURL).
package tailnet

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"strconv"

	"tailscale.com/tsnet"

	"github.com/brambroza/helpdesk-agent/client/internal/config"
	"github.com/brambroza/helpdesk-agent/client/internal/forward"
)

type Node struct {
	srv *tsnet.Server
	ip  string
	log *slog.Logger
}

// Up joins the tailnet. The first run uses cfg.AuthKey (a tagged pre-auth
// key for this tenant, e.g. tag:t-<tenantId>); later runs reuse StateDir.
func Up(ctx context.Context, cfg config.Tailnet, log *slog.Logger) (*Node, error) {
	srv := &tsnet.Server{
		Hostname:   cfg.Hostname,
		Dir:        cfg.StateDir,
		AuthKey:    cfg.AuthKey,
		ControlURL: cfg.ControlURL,
		Logf:       func(string, ...any) {}, // tsnet is very chatty
	}
	st, err := srv.Up(ctx)
	if err != nil {
		srv.Close()
		return nil, fmt.Errorf("tailnet up: %w", err)
	}
	n := &Node{srv: srv, log: log}
	for _, ip := range st.TailscaleIPs {
		if ip.Is4() {
			n.ip = ip.String()
			break
		}
	}
	return n, nil
}

func (n *Node) IP() string { return n.ip }

// Dial lets other packages (Zabbix, Wazuh) reach servers inside the tailnet.
func (n *Node) Dial(ctx context.Context, network, addr string) (net.Conn, error) {
	return n.srv.Dial(ctx, network, addr)
}

// ExposeRustDesk forwards tailnet :port to RustDesk on 127.0.0.1:port.
// Who may reach it is decided by the tailnet ACL (group:it-admin →
// tag:t-<tenant>:21118), not here.
func (n *Node) ExposeRustDesk(ctx context.Context, port int) error {
	p := strconv.Itoa(port)
	ln, err := n.srv.Listen("tcp", ":"+p)
	if err != nil {
		return err
	}
	return forward.Serve(ctx, ln, forward.TCP("127.0.0.1:"+p), n.log)
}

func (n *Node) Close() error { return n.srv.Close() }
