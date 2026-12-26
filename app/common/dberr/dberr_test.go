package dberr

import (
	"errors"
	"testing"

	"github.com/baibanser/risego/v2/errs"
)

func TestWrapPreservesFrameworkError(t *testing.T) {
	cause := errors.New("duplicate key")
	orig := errs.NewError("db.unique_violation", "唯一约束冲突", errs.WithCause(cause))
	got := Wrap(orig, "保存失败")
	var ae *errs.Error
	if !errors.As(got, &ae) {
		t.Fatalf("应保留 *errs.Error，实际 %T", got)
	}
	if ae.Code != "db.unique_violation" || ae.Status != 409 {
		t.Fatalf("应保留 code/status，实际 %s/%d", ae.Code, ae.Status)
	}
	if ae.Message != "保存失败" {
		t.Fatalf("文案应脱敏替换，实际 %q", ae.Message)
	}
	if !errors.Is(got, cause) {
		t.Fatal("应保留底层 cause 链")
	}
}

func TestWrapUnknownBecomesInternal(t *testing.T) {
	got := Wrap(errors.New("raw db error detail"), "查询失败")
	var ae *errs.Error
	if !errors.As(got, &ae) || ae.Code != "internal_error" || ae.Status != 500 {
		t.Fatalf("未知错误应落 internal_error/500，实际 %v", got)
	}
	if ae.Message != "查询失败" {
		t.Fatalf("对上应返回脱敏文案，实际 %q", ae.Message)
	}
	if Wrap(nil, "x") != nil {
		t.Fatal("nil 应返回 nil")
	}
}
