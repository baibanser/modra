package modra

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/baibanser/modra/console"
	"github.com/baibanser/modra/database/migration"
	"github.com/baibanser/modra/internal/contract"
	"github.com/baibanser/modra/internal/manifest"
)

type moduleListEntry struct {
	Name       string   `json:"name"`
	Prefix     string   `json:"prefix"`
	Exposed    bool     `json:"exposed"`
	DependsOn  []string `json:"dependsOn"`
	Routes     int      `json:"routes"`
	Migrations int      `json:"migrations"`
	Commands   []string `json:"commands"`
	Listeners  []string `json:"listeners"`
}

type routeListEntry struct {
	Method     string   `json:"method"`
	Path       string   `json:"path"`
	Name       string   `json:"name"`
	Module     string   `json:"module"`
	Handler    string   `json:"handler"`
	Middleware []string `json:"middleware"`
}

type aiContext struct {
	Schema    string     `json:"schema"`
	Framework string     `json:"framework"`
	Modules   []aiModule `json:"modules"`
}

type aiModule struct {
	Name       string                          `json:"name"`
	Prefix     string                          `json:"prefix"`
	Exposed    bool                            `json:"exposed"`
	DependsOn  []string                        `json:"dependsOn"`
	Routes     []aiRoute                       `json:"routes"`
	Config     map[string]manifest.ConfigField `json:"config,omitempty"`
	Migrations []aiMigration                   `json:"migrations"`
	Commands   []string                        `json:"commands,omitempty"`
	Listeners  []string                        `json:"listeners,omitempty"`
}

type aiRoute struct {
	Method     string   `json:"method"`
	Path       string   `json:"path"`
	Name       string   `json:"name"`
	Handler    string   `json:"handler"`
	Middleware []string `json:"middleware,omitempty"`
}

type aiMigration struct {
	Module string `json:"module"`
	Name   string `json:"name"`
	Status string `json:"status"`
}

func (a *App) builtinCommands() []console.Command {
	return []console.Command{
		{
			Name:        "api:dump",
			Description: "Generate modra.api.json from modules, routes and public API",
			Options: []console.Option{
				{Name: "out", Kind: console.OptionString, Default: "modra.api.json", Description: "output manifest path"},
				{Name: "root", Kind: console.OptionString, Default: ".", Description: "root directory for public API scan"},
				{Name: "check", Kind: console.OptionBool, Description: "check the manifest is up to date without writing"},
			},
			Run: a.runAPIDump,
		},
		{
			Name:        "ai:context",
			Description: "Print machine-readable project context for AI tools",
			Options: []console.Option{
				{Name: "json", Kind: console.OptionBool, Description: "print JSON output (the default)"},
			},
			Run: a.runAIContext,
		},
		{
			Name:        "check",
			Description: "Validate modules, package boundaries, the API manifest, or AGENTS.md",
			Arguments: []console.Argument{
				{Name: "target", Description: "modules, packages, api, or agents (default: modules, packages, api)"},
			},
			Options: []console.Option{
				{Name: "out", Kind: console.OptionString, Default: "modra.api.json", Description: "manifest path used by check api"},
				{Name: "root", Kind: console.OptionString, Default: ".", Description: "root directory for package and API scans"},
				{Name: "file", Kind: console.OptionString, Default: "AGENTS.md", Description: "agents file used by check agents"},
				{Name: "base", Kind: console.OptionString, Description: "baseline API manifest used by check api for compatibility checks"},
			},
			Run: a.runCheck,
		},
		{
			Name:        "help",
			Description: "Show help for a command",
			Arguments: []console.Argument{
				{Name: "command", Description: "command name"},
			},
			Run: a.runHelp,
		},
		{
			Name:        "migrate",
			Description: "Apply pending module migrations",
			Run:         a.runMigrate,
		},
		{
			Name:        "migrate:rollback",
			Description: "Roll back module migrations",
			Options: []console.Option{
				{Name: "step", Kind: console.OptionString, Default: "0", Description: "number of migrations, 0 for the last batch"},
			},
			Run: a.runMigrateRollback,
		},
		{
			Name:        "migrate:status",
			Description: "Show module migration status",
			Options: []console.Option{
				{Name: "json", Kind: console.OptionBool, Description: "print JSON output"},
			},
			Run: a.runMigrateStatus,
		},
		{
			Name:        "module:list",
			Description: "List registered modules",
			Options: []console.Option{
				{Name: "json", Kind: console.OptionBool, Description: "print JSON output"},
			},
			Run: a.runModuleList,
		},
		{
			Name:        "route:list",
			Description: "List registered routes",
			Options: []console.Option{
				{Name: "module", Kind: console.OptionString, Description: "filter by module name"},
				{Name: "json", Kind: console.OptionBool, Description: "print JSON output"},
			},
			Run: a.runRouteList,
		},
	}
}

func (a *App) runHelp(_ context.Context, inv *console.Invocation) error {
	commands := a.consoleCommands()
	name := inv.Arg("command")
	if name == "" {
		return writeCommandList(commands, inv.Out())
	}
	cmd, ok := findCommand(commands, name)
	if !ok {
		return fmt.Errorf("modra: unknown command %q", name)
	}
	_, err := io.WriteString(inv.Out(), cmd.Usage())
	return err
}

func (a *App) runModuleList(_ context.Context, inv *console.Invocation) error {
	routeCounts := make(map[string]int)
	for _, rt := range a.Router().Routes() {
		routeCounts[rt.Module]++
	}
	modules := a.Modules()
	entries := make([]moduleListEntry, 0, len(modules))
	for _, m := range modules {
		commands := make([]string, 0, len(m.Commands()))
		for _, cmd := range m.Commands() {
			commands = append(commands, cmd.Name)
		}
		sort.Strings(commands)
		listeners := make([]string, 0, len(m.Listeners()))
		for _, listener := range m.Listeners() {
			listeners = append(listeners, listener.Name())
		}
		sort.Strings(listeners)
		migrations := 0
		for _, src := range m.MigrationSources() {
			migrations += len(src.Migrations)
		}
		entries = append(entries, moduleListEntry{
			Name:       m.Name(),
			Prefix:     m.Prefix(),
			Exposed:    m.Exposed(),
			DependsOn:  nonNilStrings(m.DependsOn()),
			Routes:     routeCounts[m.Name()],
			Migrations: migrations,
			Commands:   commands,
			Listeners:  listeners,
		})
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].Name < entries[j].Name })

	if inv.Bool("json") {
		return writeJSON(inv.Out(), entries)
	}
	if _, err := fmt.Fprintln(inv.Out(), "NAME\tPREFIX\tEXPOSED\tROUTES\tMIGRATIONS\tCOMMANDS\tLISTENERS\tDEPENDSON"); err != nil {
		return err
	}
	for _, entry := range entries {
		if _, err := fmt.Fprintf(inv.Out(), "%s\t%s\t%t\t%d\t%d\t%s\t%s\t%s\n",
			entry.Name, entry.Prefix, entry.Exposed, entry.Routes, entry.Migrations,
			strings.Join(entry.Commands, ","), strings.Join(entry.Listeners, ","), strings.Join(entry.DependsOn, ",")); err != nil {
			return err
		}
	}
	return nil
}

func (a *App) runRouteList(_ context.Context, inv *console.Invocation) error {
	filter := inv.Option("module")
	if filter != "" {
		found := false
		for _, m := range a.Modules() {
			if m.Name() == filter {
				found = true
				break
			}
		}
		if !found {
			return fmt.Errorf("modra: unknown module %q", filter)
		}
	}

	routes := a.Router().Routes()
	entries := make([]routeListEntry, 0, len(routes))
	for _, rt := range routes {
		if filter != "" && rt.Module != filter {
			continue
		}
		middleware := make([]string, len(rt.Middleware))
		copy(middleware, rt.Middleware)
		entries = append(entries, routeListEntry{
			Method:     rt.Method,
			Path:       rt.Path,
			Name:       rt.Name,
			Module:     rt.Module,
			Handler:    rt.Handler,
			Middleware: middleware,
		})
	}
	sort.Slice(entries, func(i, j int) bool {
		if entries[i].Path != entries[j].Path {
			return entries[i].Path < entries[j].Path
		}
		if entries[i].Method != entries[j].Method {
			return entries[i].Method < entries[j].Method
		}
		return entries[i].Name < entries[j].Name
	})

	if inv.Bool("json") {
		return writeJSON(inv.Out(), entries)
	}
	if _, err := fmt.Fprintln(inv.Out(), "METHOD\tPATH\tNAME\tMODULE\tHANDLER\tMIDDLEWARE"); err != nil {
		return err
	}
	for _, entry := range entries {
		if _, err := fmt.Fprintf(inv.Out(), "%s\t%s\t%s\t%s\t%s\t%s\n",
			entry.Method, entry.Path, entry.Name, entry.Module, entry.Handler, strings.Join(entry.Middleware, ",")); err != nil {
			return err
		}
	}
	return nil
}

func (a *App) runAPIDump(_ context.Context, inv *console.Invocation) error {
	root := inv.Option("root")
	if root == "" {
		root = "."
	}
	outPath := inv.Option("out")
	if outPath == "" {
		outPath = "modra.api.json"
	}
	data, err := a.buildManifest(root)
	if err != nil {
		return err
	}
	if inv.Bool("check") {
		existing, err := os.ReadFile(outPath) //nolint:gosec // local CLI manifest path.
		if err != nil {
			if os.IsNotExist(err) {
				return fmt.Errorf("modra: manifest %s not found; run api:dump", outPath)
			}
			return fmt.Errorf("modra: read manifest %s: %w", outPath, err)
		}
		if !bytes.Equal(existing, data) {
			return fmt.Errorf("modra: manifest %s is out of date; run api:dump", outPath)
		}
		_, err = fmt.Fprintf(inv.Out(), "api:dump: %s is up to date\n", outPath)
		return err
	}
	if err := writeManifestFile(outPath, data); err != nil {
		return err
	}
	_, err = fmt.Fprintf(inv.Out(), "api:dump: wrote %s\n", outPath)
	return err
}

func (a *App) runCheck(_ context.Context, inv *console.Invocation) error {
	target := inv.Arg("target")
	switch target {
	case "", "modules", "packages", "api", "agents":
	default:
		return fmt.Errorf("modra: check: unknown target %q (want modules, packages, api, or agents)", target)
	}
	root := inv.Option("root")
	if root == "" {
		root = "."
	}
	outPath := inv.Option("out")
	if outPath == "" {
		outPath = "modra.api.json"
	}
	agentsFile := inv.Option("file")
	if agentsFile == "" {
		agentsFile = "AGENTS.md"
	}
	basePath := inv.Option("base")

	var issues []string
	var notes []string
	ok := make([]string, 0, 4)
	runTarget := func(name string, check func() ([]string, []string)) {
		found, targetNotes := check()
		if len(found) > 0 {
			issues = append(issues, found...)
			return
		}
		ok = append(ok, "check "+name+": ok")
		notes = append(notes, targetNotes...)
	}

	if target == "" || target == "modules" {
		runTarget("modules", func() ([]string, []string) { return a.checkModules(), nil })
	}
	if target == "" || target == "packages" {
		runTarget("packages", func() ([]string, []string) {
			found, err := contract.CheckPackages(root)
			if err != nil {
				return []string{err.Error()}, nil
			}
			return found, nil
		})
	}
	if target == "" || target == "api" {
		runTarget("api", func() ([]string, []string) { return a.checkAPI(root, outPath, basePath) })
	}
	if target == "agents" {
		runTarget("agents", func() ([]string, []string) { return a.checkAgents(root, agentsFile), nil })
	}
	if len(issues) > 0 {
		return fmt.Errorf("check failed: %s", strings.Join(issues, "; "))
	}
	for _, line := range ok {
		if _, err := fmt.Fprintln(inv.Out(), line); err != nil {
			return err
		}
	}
	for _, note := range notes {
		if _, err := fmt.Fprintln(inv.Out(), note); err != nil {
			return err
		}
	}
	return nil
}

func (a *App) checkModules() []string {
	var issues []string
	if _, err := manifest.Build(Version, a.Modules(), a.Router().Routes(), nil); err != nil {
		issues = append(issues, err.Error())
	}
	for _, m := range a.Modules() {
		seen := make(map[string]bool)
		for _, src := range m.MigrationSources() {
			if src.Module != m.Name() {
				issues = append(issues, fmt.Sprintf("module %q owns migration source for %q", m.Name(), src.Module))
			}
			for _, mig := range src.Migrations {
				if strings.TrimSpace(mig.Name) == "" {
					issues = append(issues, fmt.Sprintf("module %q has a migration with an empty name", m.Name()))
					continue
				}
				if mig.Up == "" {
					issues = append(issues, fmt.Sprintf("module %q migration %q has empty Up SQL", m.Name(), mig.Name))
				}
				if seen[mig.Name] {
					issues = append(issues, fmt.Sprintf("module %q has duplicate migration %q", m.Name(), mig.Name))
				}
				seen[mig.Name] = true
			}
		}
	}
	return issues
}

func (a *App) checkAgents(root, file string) []string {
	var packages []string
	if modulePath, err := manifest.ModulePath(root); err == nil && modulePath == contract.FrameworkModulePath {
		packages = manifest.PublicPackages()
	} else {
		api, err := manifest.ScanAPI(root)
		if err != nil {
			return []string{err.Error()}
		}
		if api != nil {
			for _, pkg := range api.Packages {
				packages = append(packages, pkg.Path)
			}
		}
	}
	return contract.CheckAgents(file, contract.RenderAgentsBlock(Version, packages))
}

func (a *App) checkAPI(root, outPath, basePath string) ([]string, []string) {
	generatedManifest, data, err := a.buildManifestData(root)
	if err != nil {
		return []string{err.Error()}, nil
	}
	var issues []string
	var notes []string
	rulesManifest := generatedManifest
	existing, readErr := os.ReadFile(outPath) //nolint:gosec // local CLI manifest path.
	switch {
	case readErr == nil:
		stored, decodeErr := manifest.Decode(existing)
		if decodeErr != nil {
			issues = append(issues, fmt.Sprintf("manifest %s: %v", outPath, decodeErr))
		} else {
			rulesManifest = stored
		}
		if !bytes.Equal(existing, data) {
			issues = append(issues, fmt.Sprintf("manifest %s is out of date; run api:dump", outPath))
		}
	case os.IsNotExist(readErr):
		issues = append(issues, fmt.Sprintf("manifest %s not found; run api:dump", outPath))
	default:
		issues = append(issues, fmt.Sprintf("read manifest %s: %v", outPath, readErr))
	}
	if basePath != "" {
		compatIssues, compatNotes := checkAPICompatibility(basePath, generatedManifest.API)
		issues = append(issues, compatIssues...)
		notes = append(notes, compatNotes...)
	}
	if apiIssues, err := contract.CheckAPIRules(root, rulesManifest); err != nil {
		issues = append(issues, err.Error())
	} else {
		issues = append(issues, apiIssues...)
	}
	if exampleIssues, err := contract.CheckExamples(root); err != nil {
		issues = append(issues, err.Error())
	} else {
		issues = append(issues, exampleIssues...)
	}
	return issues, notes
}

func checkAPICompatibility(basePath string, current *manifest.API) ([]string, []string) {
	data, err := os.ReadFile(basePath) //nolint:gosec // local CLI baseline path.
	if err != nil {
		if os.IsNotExist(err) {
			return []string{fmt.Sprintf("baseline manifest %s not found", basePath)}, nil
		}
		return []string{fmt.Sprintf("read baseline manifest %s: %v", basePath, err)}, nil
	}
	base, err := manifest.Decode(data)
	if err != nil {
		return []string{fmt.Sprintf("baseline manifest %s: %v", basePath, err)}, nil
	}
	if base.API == nil {
		return []string{fmt.Sprintf("baseline manifest %s has no api section", basePath)}, nil
	}

	var issues []string
	var allowed []manifest.APIChange
	for _, change := range manifest.CompareAPI(base.API, current) {
		if change.OldStability == "frozen" {
			issues = append(issues, fmt.Sprintf("breaking API change in frozen symbol %s: %s", apiChangeTarget(change), change.Detail))
			continue
		}
		allowed = append(allowed, change)
	}
	if len(issues) > 0 || len(allowed) == 0 {
		return issues, nil
	}
	notes := []string{fmt.Sprintf("check api: %d breaking change(s) allowed in provisional symbols", len(allowed))}
	for _, change := range allowed {
		notes = append(notes, fmt.Sprintf("  %s: %s", apiChangeTarget(change), change.Detail))
	}
	return nil, notes
}

func apiChangeTarget(change manifest.APIChange) string {
	if change.Symbol == "" {
		return change.ImportPath + " (package)"
	}
	return change.ImportPath + "." + change.Symbol
}

func (a *App) runAIContext(ctx context.Context, inv *console.Invocation) error {
	if ctx == nil {
		ctx = context.Background()
	}
	base, err := manifest.Build(Version, a.Modules(), a.Router().Routes(), nil)
	if err != nil {
		return err
	}
	var sources []migration.Source
	hasMigrations := false
	for _, m := range a.Modules() {
		for _, src := range m.MigrationSources() {
			sources = append(sources, src)
			if len(src.Migrations) > 0 {
				hasMigrations = true
			}
		}
	}
	statuses := make(map[string]string)
	if db := a.DB(); db != nil && hasMigrations {
		report, err := migration.NewRunner(db).Status(ctx, sources...)
		if err != nil {
			return err
		}
		for _, st := range report {
			status := "pending"
			switch {
			case st.Dirty:
				status = "dirty"
			case st.Applied:
				status = "applied"
			}
			statuses[st.Module+"\x00"+st.Name] = status
		}
	}

	out := aiContext{
		Schema:    "modra.context/v1",
		Framework: Version,
		Modules:   make([]aiModule, 0, len(base.Modules)),
	}
	for _, mm := range base.Modules {
		item := aiModule{
			Name:       mm.Name,
			Prefix:     mm.Prefix,
			Exposed:    mm.Exposed,
			DependsOn:  nonNilStrings(mm.DependsOn),
			Routes:     make([]aiRoute, 0, len(mm.Routes)),
			Migrations: make([]aiMigration, 0, len(mm.Migrations)),
			Commands:   nonNilStrings(mm.Commands),
			Listeners:  nonNilStrings(mm.Listeners),
		}
		if len(mm.Config) > 0 {
			item.Config = mm.Config
		}
		for _, rt := range mm.Routes {
			item.Routes = append(item.Routes, aiRoute{
				Method:     rt.Method,
				Path:       rt.Path,
				Name:       rt.Name,
				Handler:    rt.Handler,
				Middleware: append([]string(nil), rt.Middleware...),
			})
		}
		for _, name := range mm.Migrations {
			status := statuses[mm.Name+"\x00"+name]
			if status == "" {
				status = "unknown"
			}
			item.Migrations = append(item.Migrations, aiMigration{Module: mm.Name, Name: name, Status: status})
		}
		out.Modules = append(out.Modules, item)
	}
	return writeJSON(inv.Out(), out)
}

func (a *App) buildManifest(root string) ([]byte, error) {
	_, data, err := a.buildManifestData(root)
	return data, err
}

func (a *App) buildManifestData(root string) (*manifest.Manifest, []byte, error) {
	api, err := manifest.ScanAPI(root)
	if err != nil {
		return nil, nil, err
	}
	m, err := manifest.Build(Version, a.Modules(), a.Router().Routes(), api)
	if err != nil {
		return nil, nil, err
	}
	data, err := manifest.Encode(m)
	if err != nil {
		return nil, nil, err
	}
	return m, data, nil
}

func (a *App) migrateCLI(ctx context.Context, out io.Writer, args []string) error {
	db := a.DB()
	if db == nil {
		return errors.New("modra: database not configured")
	}
	var sources []migration.Source
	for _, m := range a.Modules() {
		sources = append(sources, m.MigrationSources()...)
	}
	return migration.RunCLI(ctx, db, sources, args, out)
}

func (a *App) runMigrate(ctx context.Context, inv *console.Invocation) error {
	return a.migrateCLI(ctx, inv.Out(), []string{"migrate"})
}

func (a *App) runMigrateStatus(ctx context.Context, inv *console.Invocation) error {
	args := []string{"status"}
	if inv.Bool("json") {
		args = append(args, "--json")
	}
	return a.migrateCLI(ctx, inv.Out(), args)
}

func (a *App) runMigrateRollback(ctx context.Context, inv *console.Invocation) error {
	step := inv.Option("step")
	if step == "" {
		step = "0"
	}
	return a.migrateCLI(ctx, inv.Out(), []string{"rollback", "--step", step})
}

func writeJSON(out io.Writer, v any) error {
	enc := json.NewEncoder(out)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}

func writeManifestFile(path string, data []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return fmt.Errorf("modra: create manifest directory: %w", err)
	}
	tmp, err := os.CreateTemp(dir, ".modra-api-*.tmp")
	if err != nil {
		return fmt.Errorf("modra: create manifest temp file: %w", err)
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpName)
		}
	}()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("modra: write manifest: %w", err)
	}
	if err := tmp.Chmod(0o644); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("modra: chmod manifest: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("modra: close manifest: %w", err)
	}
	if err := os.Rename(tmpName, path); err != nil {
		return fmt.Errorf("modra: replace manifest: %w", err)
	}
	cleanup = false
	return nil
}

func nonNilStrings(values []string) []string {
	if values == nil {
		return []string{}
	}
	return append([]string(nil), values...)
}
