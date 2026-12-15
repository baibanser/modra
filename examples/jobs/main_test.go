package main

import (
	"bytes"
	"context"
	"strings"
	"testing"
	"time"

	"github.com/baibanser/modra"
	"github.com/baibanser/modra/testkit"
)

func TestJobsExampleFlow(t *testing.T) {
	db := testkit.NewDB(t)
	ctx := context.Background()
	var out bytes.Buffer
	svc, mod := jobsModule(db, &out)
	app := modra.New(
		modra.Modules(mod),
		modra.DB("", db),
		modra.EventBus(svc.bus),
		modra.ConsoleOutput(&out),
		modra.Logger(discardLogger()),
	)

	if err := app.RunConsole(ctx, []string{"migrate"}); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	out.Reset()
	if err := app.RunConsole(ctx, []string{"jobs:enqueue", "hello"}); err != nil {
		t.Fatalf("jobs:enqueue: %v", err)
	}
	if !strings.Contains(out.String(), "event: hello") || !strings.Contains(out.String(), "enqueued") {
		t.Fatalf("enqueue output = %q", out.String())
	}
	var notes int
	if err := db.QueryRow(ctx, `SELECT count(*) FROM jobs_notes WHERE message = 'hello'`).Scan(&notes); err != nil || notes != 1 {
		t.Fatalf("notes = %d, %v", notes, err)
	}
	if _, err := svc.queue.Driver().Reserve(ctx, []string{"default"}, 30*time.Second, "check"); err == nil {
		t.Fatal("job should not be in queue before relay")
	}

	out.Reset()
	if err := app.RunConsole(ctx, []string{"outbox:relay", "--once"}); err != nil {
		t.Fatalf("outbox:relay: %v", err)
	}
	if !strings.Contains(out.String(), "relayed 1") {
		t.Fatalf("relay output = %q", out.String())
	}
	out.Reset()
	if err := app.RunConsole(ctx, []string{"queue:once"}); err != nil {
		t.Fatalf("queue:once: %v", err)
	}
	if !strings.Contains(out.String(), "handler: hello") {
		t.Fatalf("worker output = %q", out.String())
	}
}
