package migration

import (
	"crypto/sha256"
	"encoding/hex"
	"time"
)

// Migration is a single SQL migration. Up and Down should contain one
// statement each in v0.2.
type Migration struct {
	Name               string
	Up                 string
	Down               string
	DisableTransaction bool
}

// Source groups migrations owned by a module.
type Source struct {
	Module     string
	Migrations []Migration
}

// Status describes one migration.
type Status struct {
	Module          string
	Name            string
	Applied         bool
	Dirty           bool
	Checksum        string
	AppliedChecksum string
	Batch           int
	AppliedAt       time.Time
}

func checksum(sql string) string {
	sum := sha256.Sum256([]byte(sql))
	return hex.EncodeToString(sum[:])
}
