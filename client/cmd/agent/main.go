// Command agent is the background service: Windows Service on Windows,
// LaunchDaemon on macOS.
//
//	agent -config <path> install|uninstall|start|stop   manage the service
//	agent -config <path>                                run in the foreground
package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"net"
	"os"
	"runtime"
	"sync/atomic"
	"time"

	"github.com/kardianos/service"

	"github.com/brambroza/helpdesk-agent/client/internal/agent"
	"github.com/brambroza/helpdesk-agent/client/internal/collector"
	"github.com/brambroza/helpdesk-agent/client/internal/config"
	"github.com/brambroza/helpdesk-agent/client/internal/integrations/wazuh"
	"github.com/brambroza/helpdesk-agent/client/internal/integrations/zabbix"
	"github.com/brambroza/helpdesk-agent/client/internal/patch"
	"github.com/brambroza/helpdesk-agent/client/internal/tailnet"
)

var version = "0.1.0" // set with -ldflags "-X main.version=..."

type program struct {
	cfgPath string
	cancel  context.CancelFunc
	done    chan struct{}
	log     *slog.Logger
}

func (p *program) Start(service.Service) error {
	cfg, err := config.Load(p.cfgPath)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithCancel(context.Background())
	p.cancel, p.done = cancel, make(chan struct{})
	go func() {
		defer close(p.done)
		if err := p.run(ctx, cfg); err != nil {
			p.log.Error("agent stopped", "err", err)
		}
	}()
	return nil
}

func (p *program) Stop(service.Service) error {
	if p.cancel != nil {
		p.cancel()
		<-p.done
	}
	return nil
}

func (p *program) run(ctx context.Context, cfg config.Config) error {
	var (
		node         *tailnet.Node
		remoteActive atomic.Bool // set by the remote flow (next step)
	)
	dial := (&net.Dialer{}).DialContext
	if cfg.Tailnet.Enabled {
		n, err := tailnet.Up(ctx, cfg.Tailnet, p.log)
		if err != nil {
			return err
		}
		defer n.Close()
		node, dial = n, n.Dial
		p.log.Info("tailnet up", "ip", n.IP())
		if cfg.RustDesk.Enabled {
			go func() {
				if err := n.ExposeRustDesk(ctx, cfg.RustDesk.LocalPort); err != nil && ctx.Err() == nil {
					p.log.Error("rustdesk forward stopped", "err", err)
				}
			}()
		}
	}

	var sinks []agent.Sink
	if cfg.Zabbix.Enabled {
		z := zabbix.New(cfg.Zabbix.Server, cfg.Zabbix.Host, time.Duration(cfg.Zabbix.TimeoutSeconds)*time.Second)
		z.Dial = dial // Zabbix server can sit inside the tailnet
		sinks = append(sinks, z)
	}
	if cfg.Wazuh.Enabled {
		switch cfg.Wazuh.Mode {
		case "file":
			sinks = append(sinks, &wazuh.FileSink{Path: cfg.Wazuh.FilePath})
		case "syslog":
			sinks = append(sinks, &wazuh.SyslogSink{Addr: cfg.Wazuh.SyslogAddr, Proto: cfg.Wazuh.SyslogProto, Hostname: cfg.DeviceName, Dial: dial})
		}
	}

	col := &collector.Collector{AgentVersion: version, RemoteActive: remoteActive.Load}
	if node != nil {
		col.TailnetIP = node.IP
	}
	a := &agent.Agent{TenantID: cfg.TenantID, Device: cfg.DeviceName, Interval: cfg.Interval(), Collector: col, Sinks: sinks, Log: p.log}
	if cfg.PatchIntervalHours >= 0 {
		a.Patch, a.PatchInterval = patch.Native{}, cfg.PatchInterval()
	}
	return a.Run(ctx)
}

func main() {
	cfgPath := flag.String("config", defaultConfigPath(), "path to config.json")
	flag.Parse()

	log := slog.New(slog.NewTextHandler(os.Stderr, nil))
	prg := &program{cfgPath: *cfgPath, log: log}
	svc, err := service.New(prg, &service.Config{
		Name:        "GoAlongHelpdeskAgent",
		DisplayName: "GO Along IT Helpdesk Agent",
		Description: "IT support agent: issue reporting, health metrics, remote assistance.",
		Arguments:   []string{"-config", *cfgPath},
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if action := flag.Arg(0); action != "" {
		if err := service.Control(svc, action); err != nil {
			fmt.Fprintf(os.Stderr, "%s: %v (valid: %v)\n", action, err, service.ControlAction)
			os.Exit(1)
		}
		return
	}
	if err := svc.Run(); err != nil {
		log.Error("service run", "err", err)
		os.Exit(1)
	}
}

func defaultConfigPath() string {
	if runtime.GOOS == "windows" {
		return `C:\ProgramData\GoAlong\HelpdeskAgent\config.json`
	}
	return "/Library/Application Support/GoAlong/HelpdeskAgent/config.json"
}
