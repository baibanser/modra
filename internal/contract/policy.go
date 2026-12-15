package contract

import "strings"

var forbiddenPackageNames = map[string]bool{
	"util":    true,
	"common":  true,
	"helper":  true,
	"base":    true,
	"core":    true,
	"misc":    true,
	"testing": true,
	"crypto":  true,
	"http":    true,
	"log":     true,
}

// frameworkAllowedImports lists allowed project imports (relative to the
// framework module path) for each framework package. Standard library imports
// are always allowed; external imports are controlled by
// frameworkAllowedExternal.
var frameworkAllowedImports = map[string][]string{
	"":                   {"module", "config", "routing", "web", "database", "database/migration", "console", "event", "observability", "internal/lifecycle", "internal/manifest", "internal/contract"},
	"module":             {"config", "routing", "web", "console", "database/migration", "event"},
	"config":             nil,
	"routing":            {"web"},
	"web":                nil,
	"database":           {"database/raw"},
	"database/raw":       nil,
	"database/migration": {"database"},
	"database/schema":    nil,
	"orm":                {"database", "database/raw"},
	"view":               {"web"},
	"validation":         nil,
	"session":            {"web"},
	"cache":              nil,
	"storage":            nil,
	"auth":               {"web"},
	"console":            nil,
	"event":              {"observability"},
	"observability":      {"web"},
	"queue":              {"observability"},
	"queue/postgres":     {"database", "database/migration", "queue"},
	"queue/outbox":       {"database", "database/migration", "queue", "observability"},
	"scheduler":          {"observability"},
	"testkit":            {"", "module", "database", "config"},
	"internal/lifecycle": nil,
	"internal/manifest":  {"module", "routing"},
	"internal/contract":  {"internal/manifest"},
}

var frameworkAllowedExternal = map[string][]string{
	"database":           {"github.com/jackc/pgx/v5"},
	"database/migration": {"github.com/jackc/pgx/v5"},
	"auth":               {"golang.org/x/crypto/bcrypt"},
	"event":              {"go.opentelemetry.io/otel"},
	"observability":      {"go.opentelemetry.io/otel", "github.com/jackc/pgx/v5"},
	"queue":              {"go.opentelemetry.io/otel"},
	"scheduler":          {"go.opentelemetry.io/otel"},
}

func containsString(list []string, value string) bool {
	for _, item := range list {
		if item == value {
			return true
		}
	}
	return false
}

func externalImportAllowed(list []string, importPath string) bool {
	for _, prefix := range list {
		if importPath == prefix || strings.HasPrefix(importPath, prefix+"/") {
			return true
		}
	}
	return false
}

// forbiddenEdge returns a reason when fromImportRel must not import
// toImportRel (both relative to the current module).
func forbiddenEdge(fromImportRel, toImportRel string) string {
	fromBase := lastSegment(fromImportRel)
	toBase := lastSegment(toImportRel)
	switch {
	case (relAtOrUnder(fromImportRel, "web") || fromBase == "web") &&
		(relAtOrUnder(toImportRel, "routing") || relAtOrUnder(toImportRel, "view") ||
			relAtOrUnder(toImportRel, "session") || relAtOrUnder(toImportRel, "auth")):
		return "web must not import " + toImportRel
	case (relAtOrUnder(fromImportRel, "database") || fromBase == "database") &&
		(relAtOrUnder(toImportRel, "orm") || toBase == "orm"):
		return "database must not import orm"
	case (relAtOrUnder(fromImportRel, "module") || fromBase == "module") && toImportRel == "":
		return "module must not import the root modra package"
	case toBase == "testkit" || relAtOrUnder(toImportRel, "testkit"):
		return "production code must not import testkit"
	case strings.HasPrefix(toImportRel, "examples/") || strings.HasPrefix(toImportRel, "spikes/") || strings.HasPrefix(toImportRel, "cmd/"):
		return "library code must not import example, spike, or cmd packages"
	}
	return ""
}

func relAtOrUnder(rel, target string) bool {
	return rel == target || strings.HasPrefix(rel, target+"/")
}
