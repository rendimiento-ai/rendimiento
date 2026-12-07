package api

import (
	"context"
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/rendimiento-ai/rendimiento/internal/logarchive"
	"github.com/rendimiento-ai/rendimiento/internal/pipeline"
	"github.com/rendimiento-ai/rendimiento/internal/spec"
	"github.com/rendimiento-ai/rendimiento/internal/store"
)

type testLogObjects map[string][]byte

func (o testLogObjects) Put(_ context.Context, key string, data []byte) error {
	o[key] = data
	return nil
}

func (o testLogObjects) Get(_ context.Context, key string) ([]byte, error) {
	if data, ok := o[key]; ok {
		return data, nil
	}
	return nil, logarchive.ErrExpired
}

func TestStepLogAcrossArchivedRetry(t *testing.T) {
	e := newEnv(t, false)
	ctx := context.Background()
	archive := &logarchive.Archive{Objects: testLogObjects{}, Store: e.store, Log: e.s.Log, Settle: time.Nanosecond}
	e.s.Logs = archive

	app := &store.App{Name: "archived-retry", Repo: "o/archived-retry", Spec: spec.Spec{Services: []spec.Service{{Name: "web"}}}}
	if err := e.store.CreateApp(ctx, app); err != nil {
		t.Fatal(err)
	}
	const step = "web:test"
	run := &store.Run{AppID: app.ID, SHA: "a", Branch: "test-branch", Event: "push"}
	if err := e.store.CreateRun(ctx, run, []pipeline.Step{{ID: step, Service: "web", Kind: pipeline.KindTest}}); err != nil {
		t.Fatal(err)
	}
	finish := func(log string, stepStatus pipeline.Status, runStatus string) {
		t.Helper()
		claimed, err := e.store.ClaimRun(ctx, nil)
		if err != nil || claimed == nil || claimed.ID != run.ID {
			t.Fatalf("claim run %d: got %+v, %v", run.ID, claimed, err)
		}
		if err := e.store.AppendLog(ctx, run.ID, step, log); err != nil {
			t.Fatal(err)
		}
		if err := e.store.UpdateStep(ctx, run.ID, step, pipeline.StepResult{Status: stepStatus}); err != nil {
			t.Fatal(err)
		}
		if err := e.store.FinishRun(ctx, run.ID, runStatus, ""); err != nil {
			t.Fatal(err)
		}
	}
	sweep := func() {
		t.Helper()
		if n, err := archive.Sweep(ctx); n != 1 || err != nil {
			t.Fatalf("archive sweep: got %d steps, %v; want one step", n, err)
		}
	}

	cookie := e.session(t, "p0dxD")
	runPath := fmt.Sprintf("/api/runs/%d", run.ID)
	checkLog := func(phase, want string) {
		t.Helper()
		r, got := e.do(t, http.MethodGet, runPath+"/steps/"+step+"/log", "", cookie, nil)
		if r.StatusCode != http.StatusOK || got != want {
			t.Fatalf("%s: got HTTP %d with %q; want HTTP 200 with %q", phase, r.StatusCode, got, want)
		}
	}

	const first = "first attempt failed\n"
	const second = "second attempt passed\n"
	finish(first, pipeline.StatusFailed, store.RunFailed)
	sweep()
	checkLog("first attempt archived", first)

	if r, body := e.do(t, http.MethodPost, runPath+"/retry", "", cookie, nil); r.StatusCode != http.StatusOK {
		t.Fatalf("retry: HTTP %d: %s", r.StatusCode, body)
	}
	finish(second, pipeline.StatusSucceeded, store.RunSucceeded)
	want := first + "\n=== retry 1: running again what did not pass ===\n" + second
	checkLog("retry still in PostgreSQL", want)
	sweep()
	checkLog("both attempts archived", want)
}
