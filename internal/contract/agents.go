package contract

import (
	"fmt"
	"os"
	"sort"
	"strings"
)

const (
	AgentsBeginMarker = "<!-- modra:contract:begin -->"
	AgentsEndMarker   = "<!-- modra:contract:end -->"
)

// RenderAgentsBlock renders the managed AGENTS.md block including markers. The
// returned string does not include a trailing newline.
func RenderAgentsBlock(version string, packages []string) string {
	sorted := append([]string(nil), packages...)
	sort.Strings(sorted)

	var b strings.Builder
	b.WriteString(AgentsBeginMarker)
	b.WriteString("\n")
	b.WriteString("Framework: " + version + "\n")
	b.WriteString("Public packages:\n")
	for _, path := range sorted {
		b.WriteString("- " + path + "\n")
	}
	b.WriteString("Contract checks: app.RunConsole(ctx, args) -> \"api:dump --check\", \"check packages\", \"check api\", \"check agents\", \"ai:context --json\"\n")
	b.WriteString(AgentsEndMarker)
	return b.String()
}

// CheckAgents verifies that file exists and contains exactly one managed block
// matching expectedBlock (which includes markers and has no trailing newline).
func CheckAgents(file, expectedBlock string) []string {
	data, err := os.ReadFile(file) //nolint:gosec // path is a local CLI/test argument, not remote input
	if err != nil {
		if os.IsNotExist(err) {
			return []string{fmt.Sprintf("agents file %s not found", file)}
		}
		return []string{fmt.Sprintf("read agents file %s: %v", file, err)}
	}
	text := string(data)
	beginCount := strings.Count(text, AgentsBeginMarker)
	endCount := strings.Count(text, AgentsEndMarker)
	if beginCount != 1 || endCount != 1 {
		return []string{fmt.Sprintf("agents file %s must contain exactly one managed block (found %d begin, %d end markers)", file, beginCount, endCount)}
	}
	begin := strings.Index(text, AgentsBeginMarker)
	end := strings.Index(text, AgentsEndMarker)
	if end < begin {
		return []string{fmt.Sprintf("agents file %s has managed block markers in the wrong order", file)}
	}
	actual := text[begin : end+len(AgentsEndMarker)]
	if actual != expectedBlock {
		return []string{fmt.Sprintf("agents file %s managed block is out of date; regenerate it with the contract block for this framework version", file)}
	}
	return nil
}
