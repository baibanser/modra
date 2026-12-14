package manifest

import (
	"reflect"
	"testing"
)

func compatAPI(path string, symbols ...APISymbol) *API {
	return &API{Packages: []APIPackage{{Path: path, Symbols: symbols}}}
}

func compatSymbol(name, kind, signature, stability string) APISymbol {
	return APISymbol{Name: name, Kind: kind, Signature: signature, Stability: stability}
}

func changeDetails(changes []APIChange) []string {
	var details []string
	for _, change := range changes {
		details = append(details, change.Detail)
	}
	return details
}

func TestCompareAPIAdditiveChanges(t *testing.T) {
	base := compatAPI("example.com/app",
		compatSymbol("Config", "type", "type Config struct {\n\tName string\n\tCount int\n}", "frozen"),
		compatSymbol("Run", "func", "func Run() error", "frozen"),
	)
	current := &API{
		Packages: []APIPackage{
			{
				Path: "example.com/app",
				Symbols: []APISymbol{
					compatSymbol("Config", "type", "type Config struct {\n\tName string\n\tCount int\n\tEnabled bool\n}", "frozen"),
					compatSymbol("Run", "func", "func Run() error", "frozen"),
					compatSymbol("RunWith", "func", "func RunWith(name string) error", "provisional"),
				},
			},
			{
				Path: "example.com/app/extra",
				Symbols: []APISymbol{
					compatSymbol("New", "func", "func New() *Thing", "provisional"),
				},
			},
		},
	}
	if changes := CompareAPI(base, current); len(changes) != 0 {
		t.Fatalf("additive changes reported: %#v", changes)
	}
}

func TestCompareAPIRemovals(t *testing.T) {
	base := &API{
		Packages: []APIPackage{
			{
				Path: "example.com/app/frozen",
				Symbols: []APISymbol{
					compatSymbol("Keep", "func", "func Keep()", "frozen"),
					compatSymbol("Drop", "func", "func Drop()", "frozen"),
				},
			},
			{
				Path: "example.com/app/provisional",
				Symbols: []APISymbol{
					compatSymbol("Drop", "func", "func Drop()", "provisional"),
				},
			},
			{
				Path: "example.com/app/gone-frozen",
				Symbols: []APISymbol{
					compatSymbol("Old", "func", "func Old()", "frozen"),
				},
			},
			{
				Path: "example.com/app/gone-provisional",
				Symbols: []APISymbol{
					compatSymbol("Old", "func", "func Old()", "provisional"),
				},
			},
		},
	}
	current := &API{
		Packages: []APIPackage{
			{Path: "example.com/app/frozen", Symbols: []APISymbol{compatSymbol("Keep", "func", "func Keep()", "frozen")}},
			{Path: "example.com/app/provisional", Symbols: []APISymbol{}},
		},
	}
	changes := CompareAPI(base, current)
	if len(changes) != 4 {
		t.Fatalf("changes = %#v", changes)
	}
	want := []APIChange{
		{ImportPath: "example.com/app/frozen", Symbol: "Drop", OldStability: "frozen", Breaking: true, Detail: "symbol removed"},
		{ImportPath: "example.com/app/gone-frozen", OldStability: "frozen", Breaking: true, Detail: "package removed"},
		{ImportPath: "example.com/app/gone-provisional", OldStability: "provisional", Breaking: true, Detail: "package removed"},
		{ImportPath: "example.com/app/provisional", Symbol: "Drop", OldStability: "provisional", Breaking: true, Detail: "symbol removed"},
	}
	if !reflect.DeepEqual(changes, want) {
		t.Fatalf("changes =\n%#v\nwant\n%#v", changes, want)
	}
}

func TestCompareAPISymbolRules(t *testing.T) {
	tests := []struct {
		name       string
		oldSym     APISymbol
		newSym     APISymbol
		wantDetail []string
	}{
		{
			name:   "unchanged",
			oldSym: compatSymbol("Run", "func", "func Run() error", "frozen"),
			newSym: compatSymbol("Run", "func", "func Run() error", "frozen"),
		},
		{
			name:       "func signature changed",
			oldSym:     compatSymbol("Run", "func", "func Run() error", "frozen"),
			newSym:     compatSymbol("Run", "func", "func Run(ctx Context) error", "frozen"),
			wantDetail: []string{"signature changed"},
		},
		{
			name:       "const type changed",
			oldSym:     compatSymbol("Max", "const", "const Max int", "frozen"),
			newSym:     compatSymbol("Max", "const", "const Max int64", "frozen"),
			wantDetail: []string{"signature changed"},
		},
		{
			name:       "kind changed",
			oldSym:     compatSymbol("Store", "type", "type Store struct{}", "frozen"),
			newSym:     compatSymbol("Store", "interface", "type Store interface{}", "frozen"),
			wantDetail: []string{"kind changed from type to interface"},
		},
		{
			name:       "stability demoted",
			oldSym:     compatSymbol("Run", "func", "func Run() error", "frozen"),
			newSym:     compatSymbol("Run", "func", "func Run() error", "provisional"),
			wantDetail: []string{"stability changed from frozen to provisional"},
		},
		{
			name:   "stability promoted",
			oldSym: compatSymbol("Run", "func", "func Run() error", "provisional"),
			newSym: compatSymbol("Run", "func", "func Run() error", "frozen"),
		},
		{
			name:       "interface method added",
			oldSym:     compatSymbol("Store", "interface", "type Store interface {\n\tGet() error\n}", "frozen"),
			newSym:     compatSymbol("Store", "interface", "type Store interface {\n\tGet() error\n\tPut() error\n}", "frozen"),
			wantDetail: []string{"interface definition changed"},
		},
		{
			name:   "struct field added",
			oldSym: compatSymbol("Config", "type", "type Config struct {\n\tName string\n}", "frozen"),
			newSym: compatSymbol("Config", "type", "type Config struct {\n\tName    string\n\tEnabled bool\n}", "frozen"),
		},
		{
			name:       "struct field removed",
			oldSym:     compatSymbol("Config", "type", "type Config struct {\n\tName    string\n\tEnabled bool\n}", "frozen"),
			newSym:     compatSymbol("Config", "type", "type Config struct {\n\tName string\n}", "frozen"),
			wantDetail: []string{"struct field Enabled removed"},
		},
		{
			name:       "struct field type changed",
			oldSym:     compatSymbol("Config", "type", "type Config struct {\n\tCount int\n}", "frozen"),
			newSym:     compatSymbol("Config", "type", "type Config struct {\n\tCount string\n}", "frozen"),
			wantDetail: []string{"struct field Count type changed from int to string"},
		},
		{
			name:       "struct field tag changed",
			oldSym:     compatSymbol("Config", "type", "type Config struct {\n\tName string `json:\"name\"`\n}", "frozen"),
			newSym:     compatSymbol("Config", "type", "type Config struct {\n\tName string `json:\"title\"`\n}", "frozen"),
			wantDetail: []string{"struct field Name tag changed"},
		},
		{
			name:   "struct unexported field changed",
			oldSym: compatSymbol("Config", "type", "type Config struct {\n\tName string\n\tcount int\n}", "frozen"),
			newSym: compatSymbol("Config", "type", "type Config struct {\n\tName string\n\tcount int64\n\tcache bool\n}", "frozen"),
		},
		{
			name:       "struct embedded field removed",
			oldSym:     compatSymbol("Config", "type", "type Config struct {\n\tBase\n\tName string\n}", "frozen"),
			newSym:     compatSymbol("Config", "type", "type Config struct {\n\tName string\n}", "frozen"),
			wantDetail: []string{"struct embedded field Base removed"},
		},
		{
			name:       "struct embedded field added",
			oldSym:     compatSymbol("Config", "type", "type Config struct {\n\tName string\n}", "frozen"),
			newSym:     compatSymbol("Config", "type", "type Config struct {\n\tBase\n\tName string\n}", "frozen"),
			wantDetail: []string{"struct embedded field Base added"},
		},
		{
			name:       "struct type parameters changed",
			oldSym:     compatSymbol("Box", "type", "type Box[T any] struct {\n\tValue T\n}", "frozen"),
			newSym:     compatSymbol("Box", "type", "type Box[T comparable] struct {\n\tValue T\n}", "frozen"),
			wantDetail: []string{"struct type parameters changed"},
		},
		{
			name:       "alias target changed",
			oldSym:     compatSymbol("ID", "type", "type ID = string", "frozen"),
			newSym:     compatSymbol("ID", "type", "type ID = int64", "frozen"),
			wantDetail: []string{"type signature changed"},
		},
		{
			name:       "struct replaced by non-struct",
			oldSym:     compatSymbol("Config", "type", "type Config struct {\n\tName string\n}", "frozen"),
			newSym:     compatSymbol("Config", "type", "type Config string", "frozen"),
			wantDetail: []string{"type signature changed"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			changes := CompareAPI(
				compatAPI("example.com/app", tt.oldSym),
				compatAPI("example.com/app", tt.newSym),
			)
			if got := changeDetails(changes); !reflect.DeepEqual(got, tt.wantDetail) {
				t.Fatalf("details = %#v, want %#v (changes=%#v)", got, tt.wantDetail, changes)
			}
			for _, change := range changes {
				if change.ImportPath != "example.com/app" || change.Symbol != tt.oldSym.Name {
					t.Fatalf("unexpected change identity: %#v", change)
				}
				if change.OldStability != tt.oldSym.Stability {
					t.Fatalf("old stability = %q, want %q", change.OldStability, tt.oldSym.Stability)
				}
			}
		})
	}
}

func TestCompareAPINilSnapshots(t *testing.T) {
	if changes := CompareAPI(nil, nil); len(changes) != 0 {
		t.Fatalf("nil snapshots: %#v", changes)
	}
	base := compatAPI("example.com/app", compatSymbol("Run", "func", "func Run()", "frozen"))
	if changes := CompareAPI(nil, base); len(changes) != 0 {
		t.Fatalf("empty base: %#v", changes)
	}
	changes := CompareAPI(base, nil)
	if len(changes) != 1 || changes[0].Detail != "package removed" {
		t.Fatalf("empty current: %#v", changes)
	}
}
