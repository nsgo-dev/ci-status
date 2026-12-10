package main

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

// gatedSource answers each Load with the next queued result, waiting until one is queued.
type gatedSource struct {
	mu      sync.Mutex
	results chan loadResult
	calls   int
}

type loadResult struct {
	snapshot Snapshot
	err      error
}

func newGatedSource() *gatedSource { return &gatedSource{results: make(chan loadResult, 8)} }

func (g *gatedSource) Load(ctx context.Context) (Snapshot, error) {
	g.mu.Lock()
	g.calls++
	g.mu.Unlock()
	select {
	case r := <-g.results:
		return r.snapshot, r.err
	case <-ctx.Done():
		return Snapshot{}, ctx.Err()
	}
}

func (g *gatedSource) callCount() int {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.calls
}

func TestPanelsWaitForTheFirstSnapshot(t *testing.T) {
	source := newGatedSource()
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node { return GameRoot(cx, source) }, nsgotest.Size(1440, 900))

	app.WaitUntil(5*time.Second, func() bool { return app.Exists("id:load-card") })
	for _, panel := range []string{"text:每日任务", "text:今日运行", "id:org-avatar"} {
		if app.Exists(panel) {
			t.Errorf("%s shows placeholder data before the first snapshot", panel)
		}
	}
	if !app.Exists("text:正在读取 CI 数据…") {
		t.Error("loading card does not say what it is waiting for")
	}

	source.results <- loadResult{snapshot: fixture()}
	app.WaitUntil(5*time.Second, func() bool { return app.Exists("text:每日任务") })
	if app.Exists("id:load-card") {
		t.Error("loading card stays after the first snapshot")
	}
}

func TestFirstLoadErrorCanBeRetried(t *testing.T) {
	source := newGatedSource()
	source.results <- loadResult{err: errors.New("api down")}
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node { return GameRoot(cx, source) }, nsgotest.Size(1440, 900))

	app.WaitUntil(5*time.Second, func() bool { return app.Exists("id:load-retry") })
	if !app.Exists("text:无法读取观测数据：api down") {
		t.Error("error message missing from the loading card")
	}
	if app.Exists("text:每日任务") {
		t.Error("panels show placeholder data after a failed first load")
	}

	source.results <- loadResult{snapshot: fixture()}
	app.Press("id:load-retry")
	app.WaitUntil(5*time.Second, func() bool { return app.Exists("text:每日任务") })
	if got := source.callCount(); got != 2 {
		t.Errorf("Load called %d times, want 2: the retry replaces the scheduled reload", got)
	}
}
