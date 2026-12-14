package database

import "testing"

func BenchmarkBuildSelect(b *testing.B) {
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		q := newQuery(nil, "users").
			Select("id", "name").
			WhereEq("status", 1).
			WhereOp("age", OpGte, 18).
			OrderBy("id", Desc).
			Limit(10).
			Offset(20)
		_, _ = q.ToSQL()
	}
}
