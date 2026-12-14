package modra_test

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"testing"

	"github.com/modra-framework/modra"
)

var compatBaselinePattern = regexp.MustCompile(`^v(\d+)\.(\d+)\.(\d+)\.json$`)

func latestCompatBaseline(t *testing.T) string {
	t.Helper()
	entries, err := os.ReadDir("compat")
	if err != nil {
		t.Fatalf("read compat baselines: %v", err)
	}
	var (
		selected string
		best     [3]int
	)
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		match := compatBaselinePattern.FindStringSubmatch(entry.Name())
		if match == nil {
			continue
		}
		var version [3]int
		for i := range version {
			value, err := strconv.Atoi(match[i+1])
			if err != nil {
				t.Fatalf("parse baseline version %s: %v", entry.Name(), err)
			}
			version[i] = value
		}
		if selected == "" || compareVersion(version, best) > 0 {
			selected = entry.Name()
			best = version
		}
	}
	if selected == "" {
		t.Fatal("no compat/v<major>.<minor>.<patch>.json baseline found")
	}
	return filepath.Join("compat", selected)
}

func compareVersion(a, b [3]int) int {
	for i := range a {
		if a[i] < b[i] {
			return -1
		}
		if a[i] > b[i] {
			return 1
		}
	}
	return 0
}

func TestAPICompatibility(t *testing.T) {
	ctx := context.Background()
	baseline := latestCompatBaseline(t)
	var out bytes.Buffer
	app := modra.New(modra.ConsoleOutput(&out), modra.Logger(discardLogger()))
	if err := app.RunConsole(ctx, []string{
		"check", "api",
		"--out", "modra.api.json",
		"--root", ".",
		"--base", baseline,
	}); err != nil {
		t.Fatalf("check api --base %s: %v", baseline, err)
	}
	if got := out.String(); !bytes.Contains([]byte(got), []byte("check api: ok")) {
		t.Fatalf("check api output = %q", got)
	}
}
