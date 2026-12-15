package validation

import (
	"errors"
	"strings"
	"testing"
)

type input struct {
	Name  string   `json:"name" validate:"required,min=3,max=10"`
	Email string   `json:"email" validate:"required,email"`
	Role  string   `json:"role" validate:"in=admin,user"`
	Age   int      `json:"age" validate:"min=18,max=120"`
	Tags  []string `json:"tags" validate:"required"`
	Skip  string   `json:"-" validate:"required"`
}

func TestValidate(t *testing.T) {
	v := New()

	valid := input{Name: "alice", Email: "alice@example.com", Role: "admin", Age: 30, Tags: []string{"x"}}
	if err := v.Validate(valid); err != nil {
		t.Fatalf("valid input: %v", err)
	}
	if err := v.Validate(&valid); err != nil {
		t.Fatalf("valid pointer: %v", err)
	}

	invalid := input{Name: "a", Email: "bad", Role: "guest", Age: 10}
	err := v.Validate(invalid)
	var verrs *Errors
	if !errors.As(err, &verrs) {
		t.Fatalf("error = %T, want *Errors", err)
	}
	if !verrs.Has("name") || !verrs.Has("email") || !verrs.Has("role") || !verrs.Has("age") || !verrs.Has("tags") {
		t.Fatalf("errors = %#v", verrs.Fields)
	}
	if verrs.Has("skip") {
		t.Fatal("json:\"-\" fields must be skipped")
	}
	if len(verrs.ValidationErrors()) != 5 {
		t.Fatalf("fields = %#v", verrs.ValidationErrors())
	}
	if !strings.Contains(verrs.Error(), "name") {
		t.Fatalf("Error() = %q", verrs.Error())
	}
}

func TestValidateNonStruct(t *testing.T) {
	err := New().Validate(42)
	var verrs *Errors
	if !errors.As(err, &verrs) || !verrs.Has("_") {
		t.Fatalf("error = %v", err)
	}

	err = New().Validate(nil)
	if !errors.As(err, &verrs) || !verrs.Has("_") {
		t.Fatalf("nil error = %v", err)
	}
}

func TestParseRulesInList(t *testing.T) {
	rules := parseRules("required,in=admin,user")
	if len(rules) != 2 {
		t.Fatalf("rules = %#v", rules)
	}
	if rules[1].name != "in" || rules[1].param != "admin,user" {
		t.Fatalf("in rule = %#v", rules[1])
	}
}

func TestParseRulesAfterIn(t *testing.T) {
	rules := parseRules("in=admin,user,required")
	if len(rules) != 2 || rules[0].name != "in" || rules[0].param != "admin,user" || rules[1].name != "required" {
		t.Fatalf("rules = %#v", rules)
	}
	rules = parseRules("in=a,b,email")
	if len(rules) != 2 || rules[0].name != "in" || rules[0].param != "a,b" || rules[1].name != "email" {
		t.Fatalf("rules = %#v", rules)
	}
}

func TestValidateRuleMessages(t *testing.T) {
	type length struct {
		Code string `json:"code" validate:"len=3"`
	}
	err := New().Validate(length{Code: "ab"})
	var verrs *Errors
	if !errors.As(err, &verrs) || verrs.Fields["code"][0] != "code must have length 3" {
		t.Fatalf("error = %v", err)
	}
}
