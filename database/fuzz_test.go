package database

import "testing"

func FuzzRebind(f *testing.F) {
	f.Add("a = ? AND b = '?' -- ?", 1)
	f.Add("a = $tag$ ? $tag$ AND b = ?", 1)
	f.Add("a = /* ? /* ? */ */ ?", 1)
	f.Add(`a = E'it\'s ?' AND b = ?`, 1)
	f.Add("a = 'unterminated", 1)
	f.Fuzz(func(t *testing.T, query string, n int) {
		if n < 0 || n > 3 {
			n = 0
		}
		args := make([]any, n)
		_, _, _ = rebind(query, args, 0)
	})
}
