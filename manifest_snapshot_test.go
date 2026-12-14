package modra_test

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/modra-framework/modra"
)

func TestManifestSnapshot(t *testing.T) {
	ctx := context.Background()
	var out bytes.Buffer
	app := modra.New(modra.ConsoleOutput(&out), modra.Logger(discardLogger()))
	generatedPath := filepath.Join(t.TempDir(), "modra.api.json")
	if err := app.RunConsole(ctx, []string{"api:dump", "--out", generatedPath, "--root", "."}); err != nil {
		t.Fatalf("api:dump: %v", err)
	}
	generated, err := os.ReadFile(generatedPath)
	if err != nil {
		t.Fatalf("read generated manifest: %v", err)
	}
	if os.Getenv("MODRA_UPDATE_MANIFEST") == "1" {
		if err := os.WriteFile("modra.api.json", generated, 0o644); err != nil {
			t.Fatalf("update snapshot: %v", err)
		}
	}
	want, err := os.ReadFile("modra.api.json")
	if err != nil {
		if os.IsNotExist(err) {
			t.Fatal("modra.api.json is missing; run MODRA_UPDATE_MANIFEST=1 go test . -run TestManifestSnapshot")
		}
		t.Fatalf("read snapshot: %v", err)
	}
	if !bytes.Equal(generated, want) {
		t.Fatal("modra.api.json is out of date; run MODRA_UPDATE_MANIFEST=1 go test . -run TestManifestSnapshot")
	}

	var checkOut bytes.Buffer
	checkApp := modra.New(modra.ConsoleOutput(&checkOut), modra.Logger(discardLogger()))
	if err := checkApp.RunConsole(ctx, []string{"check", "api", "--out", "modra.api.json", "--root", "."}); err != nil {
		t.Fatalf("check api: %v", err)
	}
	if !strings.Contains(checkOut.String(), "check api: ok") {
		t.Fatalf("check api output = %q", checkOut.String())
	}
}
