package manifest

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
}

func stabilityFor(importPath string) string {
	if stability, ok := packageStability[importPath]; ok {
		return stability
	}
	return defaultStability
}
