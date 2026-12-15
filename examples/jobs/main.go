package main

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/baibanser/modra"
	"github.com/baibanser/modra/console"
	"github.com/baibanser/modra/database"
	"github.com/baibanser/modra/database/migration"
	"github.com/baibanser/modra/event"
	"github.com/baibanser/modra/module"
	"github.com/baibanser/modra/queue"
	"github.com/baibanser/modra/queue/outbox"
	"github.com/baibanser/modra/queue/postgres"
	"github.com/baibanser/modra/scheduler"
)

type jobRequested struct {
	Message string
}

func (jobRequested) EventName() string { return "jobs.requested" }

type jobsServices struct {
	bus       *event.Bus
	queue     *queue.Queue
	worker    *queue.Worker
	outbox    *outbox.Outbox
	scheduler *scheduler.Scheduler
}

func jobsModule(db *database.DB, out io.Writer) (*jobsServices, *module.Module) {
	driver := postgres.New(db)
	q := queue.New(driver)
	worker := queue.NewWorker(q, queue.WithPollInterval(50*time.Millisecond))
	_ = worker.Handle("jobs:notify", func(ctx context.Context, job *queue.Job) error {
		_, err := fmt.Fprintf(out, "handler: %s\n", job.Payload)
		return err
	})
	relay := outbox.New(db, q)
	sched := scheduler.New(scheduler.WithLogger(slog.Default()))
	_ = sched.Every("jobs:heartbeat", time.Minute, func(context.Context) error {
		_, err := fmt.Fprintln(out, "heartbeat")
		return err
	})
	bus := event.NewBus()
	svc := &jobsServices{bus: bus, queue: q, worker: worker, outbox: relay, scheduler: sched}

	migrations := []migration.Migration{
		{
			Name: "001_create_jobs_notes",
			Up:   `CREATE TABLE jobs_notes (id bigserial PRIMARY KEY, message text NOT NULL)`,
			Down: `DROP TABLE jobs_notes`,
		},
	}
	migrations = append(migrations, postgres.Migrations()...)
	migrations = append(migrations, outbox.Migrations()...)

	mod := module.New("jobs",
		module.Migrations(migration.Source{Module: "jobs", Migrations: migrations}),
		module.Listeners(event.On("jobs:audit", func(ctx context.Context, ev jobRequested) error {
			_, err := fmt.Fprintf(out, "event: %s\n", ev.Message)
			return err
		})),
		module.Commands(
			console.Command{
				Name:         "jobs:enqueue",
				Description:  "Insert a note and enqueue a job through the outbox",
				Arguments:    []console.Argument{{Name: "message", Required: true}},
				RequiresBoot: true,
				Run: func(ctx context.Context, inv *console.Invocation) error {
					message := inv.Arg("message")
					tx, err := db.Begin(ctx)
					if err != nil {
						return err
					}
					if _, err := tx.Exec(ctx, `INSERT INTO jobs_notes (message) VALUES ($1)`, message); err != nil {
						_ = tx.Rollback(ctx)
						return err
					}
					if err := relay.EnqueueTx(ctx, tx, "jobs:notify", []byte(message)); err != nil {
						_ = tx.Rollback(ctx)
						return err
					}
					if err := tx.Commit(ctx); err != nil {
						return err
					}
					if err := event.Dispatch(ctx, bus, jobRequested{Message: message}); err != nil {
						return err
					}
					_, err = fmt.Fprintln(inv.Out(), "enqueued")
					return err
				},
			},
			console.Command{
				Name:         "outbox:relay",
				Description:  "Relay unpublished outbox rows to the queue",
				RequiresBoot: true,
				Options:      []console.Option{{Name: "once", Kind: console.OptionBool, Description: "relay one batch and exit"}},
				Run: func(ctx context.Context, inv *console.Invocation) error {
					if inv.Bool("once") {
						count, err := relay.RelayOnce(ctx, 100)
						if err != nil {
							return err
						}
						_, err = fmt.Fprintf(inv.Out(), "relayed %d\n", count)
						return err
					}
					return relay.Run(ctx)
				},
			},
			console.Command{
				Name:         "queue:once",
				Description:  "Process at most one queue job",
				RequiresBoot: true,
				Run: func(ctx context.Context, inv *console.Invocation) error {
					count, err := worker.RunOnce(ctx)
					if err != nil {
						return err
					}
					_, err = fmt.Fprintf(inv.Out(), "processed %d\n", count)
					return err
				},
			},
			console.Command{
				Name:         "queue:work",
				Description:  "Run the queue worker until interrupted",
				RequiresBoot: true,
				Run: func(ctx context.Context, inv *console.Invocation) error {
					return worker.Run(ctx)
				},
			},
			console.Command{
				Name:        "schedule:run",
				Description: "Run the scheduler until interrupted",
				Run: func(ctx context.Context, inv *console.Invocation) error {
					return sched.Run(ctx)
				},
			},
		),
	)
	return svc, mod
}

func main() {
	os.Exit(run())
}

func run() int {
	logger := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelInfo}))
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	dsn := os.Getenv("MODRA_DB_DSN")
	if dsn == "" {
		dsn = "postgres://root:root@127.0.0.1:5432/postgres?sslmode=disable" //nolint:gosec // local development default; override with MODRA_DB_DSN.
	}
	db, err := database.Open(ctx, database.Config{DSN: dsn})
	if err != nil {
		logger.Error("open database", "error", err)
		return 1
	}
	svc, mod := jobsModule(db, os.Stdout)
	app := modra.New(modra.Modules(mod), modra.DB("", db), modra.EventBus(svc.bus), modra.Logger(logger))
	defer func() {
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := app.Shutdown(shutdownCtx); err != nil {
			logger.Error("shutdown", "error", err)
		}
	}()
	if err := app.RunConsole(ctx, os.Args[1:]); err != nil {
		logger.Error("jobs exited", "error", err)
		return 1
	}
	return 0
}
