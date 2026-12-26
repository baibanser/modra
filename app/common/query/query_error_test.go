package query

import (
	"errors"
	"testing"

	"github.com/baibanser/risego/v2/errs"
)

func TestBuildValidationErrorsAreInvalidArgument(t *testing.T) {
	fields := map[string]Field{"username": {Kind: KindText}}
	cases := []struct {
		name   string
		params Params
	}{
		{"offset", Params{Offset: MaxOffset + 1}},
		{"filter", Params{FilterRaw: "{bad"}},
		{"op", Params{OpRaw: "{bad"}},
		{"typed", Params{FilterRaw: `{"age":"abc"}`, OpRaw: `{"age":"="}`}},
	}
	for _, tc := range cases {
		if tc.name == "typed" {
			// 整数类型校验需要 KindInt 字段
			fields["age"] = Field{Kind: KindInt}
		}
		_, err := Build(tc.params, fields, nil, "username", "desc")
		if err == nil {
			t.Fatalf("%s: 应返回参数错误", tc.name)
		}
		var ae *errs.Error
		if !errors.As(err, &ae) {
			t.Fatalf("%s: 应返回 *errs.Error，实际 %T: %v", tc.name, err, err)
		}
		if ae.Code != "invalid_argument" || ae.Status != 422 {
			t.Fatalf("%s: 应为 invalid_argument/422，实际 %s/%d", tc.name, ae.Code, ae.Status)
		}
	}
}
