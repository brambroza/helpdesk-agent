// Package agent runs the main loop: collect a snapshot every interval and
// fan it out to every sink (Zabbix, Wazuh, later the GO Along backend).
// A failing sink is logged and never stops the others.
package agent

import (
	"context"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"

	"github.com/brambroza/helpdesk-agent/client/internal/model"
)

type Collector interface {
	Collect(ctx context.Context) (model.Snapshot, error)
}

type Sink interface {
	Name() string
	PushMetrics(ctx context.Context, s model.Snapshot) error
	PushEvent(ctx context.Context, e model.Event) error
}

// PatchChecker reads OS update state (slow; runs every PatchInterval).
type PatchChecker interface {
	Check(ctx context.Context) (model.PatchStatus, error)
}

// PatchSink is implemented by sinks that store patch state (Zabbix).
type PatchSink interface {
	PushPatch(ctx context.Context, p model.PatchStatus) error
}

type Agent struct {
	TenantID      string
	Device        string
	Interval      time.Duration
	Collector     Collector
	Sinks         []Sink
	Patch         PatchChecker  // nil = off
	PatchInterval time.Duration // default 6h
	Log           *slog.Logger

	mu           sync.Mutex
	last         model.Snapshot
	patchRunning atomic.Bool
}

// Run blocks until ctx is cancelled.
func (a *Agent) Run(ctx context.Context) error {
	if a.Log == nil {
		a.Log = slog.Default()
	}
	a.Emit(ctx, model.Event{Type: model.EventAgentStarted, Severity: "info", Message: "agent started"})
	a.tick(ctx)
	t := time.NewTicker(a.Interval)
	defer t.Stop()

	var patchC <-chan time.Time
	if a.Patch != nil {
		if a.PatchInterval <= 0 {
			a.PatchInterval = 6 * time.Hour
		}
		pt := time.NewTicker(a.PatchInterval)
		defer pt.Stop()
		patchC = pt.C
		go a.patchTick(ctx) // first check soon after start, off the metrics path
	}
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-t.C:
			a.tick(ctx)
		case <-patchC:
			go a.patchTick(ctx)
		}
	}
}

func (a *Agent) patchTick(ctx context.Context) {
	if !a.patchRunning.CompareAndSwap(false, true) {
		return // previous check still running
	}
	defer a.patchRunning.Store(false)
	st, err := a.Patch.Check(ctx)
	if err != nil {
		a.Log.Warn("patch check failed", "err", err)
		return
	}
	for _, s := range a.Sinks {
		if ps, ok := s.(PatchSink); ok {
			if err := ps.PushPatch(ctx, st); err != nil {
				a.Log.Warn("push patch failed", "sink", s.Name(), "err", err)
			}
		}
	}
}

func (a *Agent) tick(ctx context.Context) {
	snap, err := a.Collector.Collect(ctx)
	if err != nil {
		a.Log.Error("collect failed", "err", err)
		return
	}
	a.mu.Lock()
	a.last = snap
	a.mu.Unlock()
	for _, s := range a.Sinks {
		if err := s.PushMetrics(ctx, snap); err != nil {
			a.Log.Warn("push metrics failed", "sink", s.Name(), "err", err)
		}
	}
}

// Emit fills tenant/device/time and sends the event to every sink.
// The tray UI, the remote flow and ticket creation all call this.
func (a *Agent) Emit(ctx context.Context, e model.Event) {
	if e.Time.IsZero() {
		e.Time = time.Now()
	}
	e.TenantID, e.Device = a.TenantID, a.Device
	for _, s := range a.Sinks {
		if err := s.PushEvent(ctx, e); err != nil {
			a.Log.Warn("push event failed", "sink", s.Name(), "event", e.Type, "err", err)
		}
	}
}

// Last returns the most recent snapshot (attached to new tickets).
func (a *Agent) Last() model.Snapshot {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.last
}
