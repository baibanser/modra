package manifest

import "sort"

const defaultStability = "provisional"

// packageStability mirrors the stability table in API_CONVENTIONS.md and
// PACKAGE_BOUNDARIES.md. Unlisted packages default to provisional.
var packageStability = map[string]string{
	"github.com/baibanser/modra":                    "frozen",
	"github.com/baibanser/modra/module":             "frozen",
	"github.com/baibanser/modra/config":             "frozen",
	"github.com/baibanser/modra/routing":            "frozen",
	"github.com/baibanser/modra/web":                "frozen",
	"github.com/baibanser/modra/database":           "frozen",
	"github.com/baibanser/modra/database/raw":       "frozen",
	"github.com/baibanser/modra/database/migration": "frozen",
	"github.com/baibanser/modra/testkit":            "frozen",
	"github.com/baibanser/modra/validation":         "provisional",
	"github.com/baibanser/modra/session":            "provisional",
	"github.com/baibanser/modra/view":               "provisional",
	"github.com/baibanser/modra/orm":                "provisional",
	"github.com/baibanser/modra/database/schema":    "provisional",
	"github.com/baibanser/modra/cache":              "provisional",
	"github.com/baibanser/modra/storage":            "provisional",
	"github.com/baibanser/modra/auth":               "provisional",
	"github.com/baibanser/modra/console":            "provisional",
	"github.com/baibanser/modra/event":              "provisional",
	"github.com/baibanser/modra/observability":      "provisional",
	"github.com/baibanser/modra/queue":              "provisional",
	"github.com/baibanser/modra/queue/postgres":     "provisional",
	"github.com/baibanser/modra/queue/outbox":       "provisional",
	"github.com/baibanser/modra/scheduler":          "provisional",
}

func stabilityFor(importPath string) string {
	if stability, ok := packageStability[importPath]; ok {
		return stability
	}
	return defaultStability
}

// symbolStability holds symbol-level overrides keyed by "importPath:symbolName".
var symbolStability = map[string]string{
	"github.com/baibanser/modra/database/migration:Runner.Down": "provisional",
	"github.com/baibanser/modra/database/migration:RunCLI":      "provisional",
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
