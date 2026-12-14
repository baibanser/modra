package validation

import "testing"

func BenchmarkValidate(b *testing.B) {
	v := New()
	value := input{
		Name:  "alice",
		Email: "alice@example.com",
		Role:  "admin",
		Age:   30,
		Tags:  []string{"x"},
	}

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if err := v.Validate(value); err != nil {
			b.Fatal(err)
		}
	}
}

func FuzzParseRules(f *testing.F) {
	f.Add("required,min=3,max=10")
	f.Add("in=admin,user")
	f.Add("required,email")
	f.Add("")
	f.Fuzz(func(t *testing.T, tag string) {
		rules := parseRules(tag)
		for _, rule := range rules {
			_ = rule.name
			_ = rule.param
		}
	})
}
