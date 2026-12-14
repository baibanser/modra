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
	"github.com/baibanser/modra/validation":         "frozen",
	"github.com/baibanser/modra/session":            "frozen",
	"github.com/baibanser/modra/view":               "frozen",
	"github.com/baibanser/modra/orm":                "frozen",
	"github.com/baibanser/modra/database/schema":    "frozen",
	"github.com/baibanser/modra/cache":              "frozen",
	"github.com/baibanser/modra/storage":            "frozen",
	"github.com/baibanser/modra/auth":               "frozen",
	"github.com/baibanser/modra/console":            "frozen",
	"github.com/baibanser/modra/event":              "frozen",
	"github.com/baibanser/modra/observability":      "frozen",
	"github.com/baibanser/modra/queue":              "frozen",
	"github.com/baibanser/modra/queue/postgres":     "frozen",
	"github.com/baibanser/modra/queue/outbox":       "frozen",
	"github.com/baibanser/modra/scheduler":          "frozen",
}

func stabilityFor(importPath string) string {
	if stability, ok := packageStability[importPath]; ok {
		return stability
	}
	return defaultStability
}

// symbolStability holds symbol-level overrides keyed by "importPath:symbolName".
// v0.8 freezes the entire public surface, so no overrides remain.
var symbolStability = map[string]string{}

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
