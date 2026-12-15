package migration

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"

	"github.com/baibanser/modra/database"
)

// RunCLI executes a migration command. Supported commands:
//
//	migrate
//	status [--json]
//	rollback [--step N]
//
// step 0 rolls back the last batch. RunCLI returns errors instead of exiting.
func RunCLI(ctx context.Context, db *database.DB, sources []Source, args []string, out io.Writer) error {
	if out == nil {
		out = io.Discard
	}
	if len(args) == 0 {
		return errors.New("migration: usage: migrate|status|rollback")
	}

	runner := NewRunner(db)
	switch args[0] {
	case "migrate":
		if len(args) > 1 {
			return fmt.Errorf("migration: migrate takes no arguments: %q", args[1])
		}
		if err := runner.Up(ctx, sources...); err != nil {
			return err
		}
		_, err := fmt.Fprintln(out, "migrate: ok")
		return err
	case "status":
		return runStatus(ctx, runner, sources, args[1:], out)
	case "rollback":
		return runRollback(ctx, runner, sources, args[1:], out)
	default:
		return fmt.Errorf("migration: unknown command %q", args[0])
	}
}

type statusEntry struct {
	Module          string `json:"module"`
	Name            string `json:"name"`
	Applied         bool   `json:"applied"`
	Dirty           bool   `json:"dirty"`
	Drift           bool   `json:"drift"`
	Checksum        string `json:"checksum"`
	AppliedChecksum string `json:"applied_checksum,omitempty"`
	Batch           int    `json:"batch"`
	AppliedAt       string `json:"applied_at,omitempty"`
}

func runStatus(ctx context.Context, runner *Runner, sources []Source, args []string, out io.Writer) error {
	asJSON := false
	for _, arg := range args {
		switch arg {
		case "--json":
			asJSON = true
		case "-json":
			asJSON = true
		default:
			return fmt.Errorf("migration: unknown status flag %q", arg)
		}
	}

	details, err := runner.statusDetails(ctx, sources...)
	if err != nil {
		return err
	}
	entries := make([]statusEntry, 0, len(details))
	for _, detail := range details {
		st := detail.Status
		entry := statusEntry{
			Module:   st.Module,
			Name:     st.Name,
			Applied:  st.Applied,
			Dirty:    st.Dirty,
			Checksum: st.Checksum,
			Batch:    st.Batch,
		}
		if st.Applied {
			entry.AppliedChecksum = st.AppliedChecksum
			upDrift := st.AppliedChecksum != "" && st.AppliedChecksum != st.Checksum
			entry.Drift = upDrift || detail.DownDrift
			if !st.AppliedAt.IsZero() {
				entry.AppliedAt = st.AppliedAt.UTC().Format(time.RFC3339)
			}
		}
		entries = append(entries, entry)
	}

	if asJSON {
		enc := json.NewEncoder(out)
		enc.SetIndent("", "  ")
		return enc.Encode(entries)
	}

	if _, err := fmt.Fprintln(out, "MODULE\tNAME\tAPPLIED\tDIRTY\tDRIFT\tBATCH\tAPPLIED_AT"); err != nil {
		return err
	}
	for _, entry := range entries {
		if _, err := fmt.Fprintf(out, "%s\t%s\t%t\t%t\t%t\t%d\t%s\n",
			entry.Module, entry.Name, entry.Applied, entry.Dirty, entry.Drift, entry.Batch, entry.AppliedAt); err != nil {
			return err
		}
	}
	return nil
}

func runRollback(ctx context.Context, runner *Runner, sources []Source, args []string, out io.Writer) error {
	step := 0
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "--step" || arg == "-step":
			if i+1 >= len(args) {
				return errors.New("migration: --step needs a value")
			}
			i++
			n, err := strconv.Atoi(args[i])
			if err != nil || n < 0 {
				return fmt.Errorf("migration: invalid --step %q", args[i])
			}
			step = n
		case strings.HasPrefix(arg, "--step="):
			raw := strings.TrimPrefix(arg, "--step=")
			n, err := strconv.Atoi(raw)
			if err != nil || n < 0 {
				return fmt.Errorf("migration: invalid --step %q", raw)
			}
			step = n
		default:
			return fmt.Errorf("migration: unknown rollback flag %q", arg)
		}
	}

	if err := runner.Down(ctx, step, sources...); err != nil {
		return err
	}
	_, err := fmt.Fprintf(out, "rollback: ok (step %d)\n", step)
	return err
}
