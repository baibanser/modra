package manifest

import "sort"

const defaultStability = "provisional"

// packageStability mirrors the stability table in API_CONVENTIONS.md and
// PACKAGE_BOUNDARIES.md. Unlisted packages default to provisional.
var packageStability = map[string]string{
	"github.com/modra-framework/modra":                    "frozen",
	"github.com/modra-framework/modra/module":             "frozen",
	"github.com/modra-framework/modra/config":             "frozen",
	"github.com/modra-framework/modra/routing":            "frozen",
	"github.com/modra-framework/modra/web":                "frozen",
	"github.com/modra-framework/modra/database":           "frozen",
	"github.com/modra-framework/modra/database/raw":       "frozen",
	"github.com/modra-framework/modra/database/migration": "frozen",
	"github.com/modra-framework/modra/testkit":            "frozen",
	"github.com/modra-framework/modra/validation":         "provisional",
	"github.com/modra-framework/modra/session":            "provisional",
	"github.com/modra-framework/modra/view":               "provisional",
	"github.com/modra-framework/modra/orm":                "provisional",
	"github.com/modra-framework/modra/database/schema":    "provisional",
	"github.com/modra-framework/modra/cache":              "provisional",
	"github.com/modra-framework/modra/storage":            "provisional",
	"github.com/modra-framework/modra/auth":               "provisional",
	"github.com/modra-framework/modra/console":            "provisional",
	"github.com/modra-framework/modra/event":              "provisional",
	"github.com/modra-framework/modra/observability":      "provisional",
	"github.com/modra-framework/modra/queue":              "provisional",
	"github.com/modra-framework/modra/queue/postgres":     "provisional",
	"github.com/modra-framework/modra/queue/outbox":       "provisional",
	"github.com/modra-framework/modra/scheduler":          "provisional",
}

func stabilityFor(importPath string) string {
	if stability, ok := packageStability[importPath]; ok {
		return stability
	}
	return defaultStability
}

// symbolStability holds symbol-level overrides keyed by "importPath:symbolName".
var symbolStability = map[string]string{
	"github.com/modra-framework/modra/database/migration:Runner.Down": "provisional",
	"github.com/modra-framework/modra/database/migration:RunCLI":      "provisional",
}

func stabilityForSymbol(importPath, name, fallback string) string {
	if stability, ok := symbolStability[importPath+":"+name]; ok {
		return stability
	}
	return fallback
}

// StabilityFor returns the expected stability for a package symbol, applying
// package defaults and symbol-level overrides.
func StabilityFor(importPath, symbolName string) string {
	return stabilityForSymbol(importPath, symbolName, stabilityFor(importPath))
}

// PublicPackages returns the sorted import paths of the framework's public
// packages (the same source of truth used for manifest stability).
func PublicPackages() []string {
	paths := make([]string, 0, len(packageStability))
	for path := range packageStability {
		paths = append(paths, path)
	}
	sort.Strings(paths)
	return paths
}
