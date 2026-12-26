package middleware

import "testing"

func TestBearerToken(t *testing.T) {
	cases := []struct {
		header string
		want   string
	}{
		{"Bearer abc.def.ghi", "abc.def.ghi"},
		{"bearer  abc", "abc"},
		{"BEARER token", "token"},
		{"", ""},
		{"Basic abc", ""},
		{"Bearer", ""},
		{"Bearer a b", "a b"},
	}
	for _, tc := range cases {
		if got := BearerToken(tc.header); got != tc.want {
			t.Errorf("BearerToken(%q) = %q, want %q", tc.header, got, tc.want)
		}
	}
}
