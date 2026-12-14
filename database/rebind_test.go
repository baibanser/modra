package database

import "testing"

func TestRebindCommentsAndQuotes(t *testing.T) {
	tests := []struct {
		name  string
		query string
		args  int
		want  string
	}{
		{
			name:  "line comment",
			query: "a = ? -- comment ?\n AND b = ?",
			args:  2,
			want:  "a = $1 -- comment ?\n AND b = $2",
		},
		{
			name:  "block comment",
			query: "a = ? /* comment ? /* nested ? */ ? */ AND b = ?",
			args:  2,
			want:  "a = $1 /* comment ? /* nested ? */ ? */ AND b = $2",
		},
		{
			name:  "dollar quoted",
			query: "a = $$?$$ AND b = $tag$ ? $tag$ AND c = ?",
			args:  1,
			want:  "a = $$?$$ AND b = $tag$ ? $tag$ AND c = $1",
		},
		{
			name:  "escape string",
			query: `a = E'it\'s ?' AND b = ?`,
			args:  1,
			want:  `a = E'it\'s ?' AND b = $1`,
		},
		{
			name:  "standard string backslash",
			query: `a = 'x\' AND b = ?`,
			args:  1,
			want:  `a = 'x\' AND b = $1`,
		},
		{
			name:  "doubled quote",
			query: "a = 'it''s ?' AND b = ?",
			args:  1,
			want:  "a = 'it''s ?' AND b = $1",
		},
		{
			name:  "no trailing newline comment",
			query: "a = ? -- ?",
			args:  1,
			want:  "a = $1 -- ?",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			args := make([]any, tt.args)
			sql, gotArgs, err := rebind(tt.query, args, 0)
			if err != nil {
				t.Fatalf("rebind: %v", err)
			}
			if sql != tt.want {
				t.Fatalf("sql = %q, want %q", sql, tt.want)
			}
			if len(gotArgs) != tt.args {
				t.Fatalf("args = %#v", gotArgs)
			}
		})
	}

	for _, query := range []string{
		"a = /* unterminated",
		"a = $tag$ unterminated",
		"a = E'unterminated\\",
		"a = 'unterminated",
	} {
		if _, _, err := rebind(query, nil, 0); err == nil {
			t.Errorf("rebind(%q) succeeded", query)
		}
	}
}
