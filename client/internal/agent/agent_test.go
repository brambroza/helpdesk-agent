package agent

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/brambroza/helpdesk-agent/client/internal/model"
)

type fakeCollector struct{}

func (fakeCollector) Collect(context.Context) (model.Snapshot, error) {
	return model.Snapshot{Time: time.Now(), DiskPercent: 88}, nil
}

type fakeSink struct {
	name    string
	fail    bool
	mu      sync.Mutex
	metrics int
	events  []model.Event
}

func (f *fakeSink) Name() string { return f.name }
func (f *fakeSink) PushMetrics(context.Context, model.Snapshot) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.metrics++
	if f.fail {
		return errors.New("down")
	}
	return nil
}
func (f *fakeSink) PushEvent(_ context.Context, e model.Event) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.events = append(f.events, e)
	return nil
}

func TestFailingSinkDoesNotBlockOthers(t *testing.T) {
	bad, good := &fakeSink{name: "bad", fail: true}, &fakeSink{name: "good"}
	a := &Agent{TenantID: "t1", Device: "PC-1", Interval: 20 * time.Millisecond, Collector: fakeCollector{}, Sinks: []Sink{bad, good}}
	ctx, cancel := context.WithTimeout(context.Background(), 70*time.Millisecond)
	defer cancel()
	_ = a.Run(ctx)

	good.mu.Lock()
	defer good.mu.Unlock()
	if good.metrics < 2 {
		t.Fatalf("good sink got %d pushes", good.metrics)
	}
	if len(good.events) != 1 || good.events[0].Type != model.EventAgentStarted || good.events[0].TenantID != "t1" {
		t.Fatalf("events = %+v", good.events)
	}
	if a.Last().DiskPercent != 88 {
		t.Fatal("last snapshot not kept")
	}
}
