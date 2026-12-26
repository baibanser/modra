// Package dberr 归一化数据层错误（ADR-101）：保留框架已标准化的业务码与 HTTP 状态，
// 未知错误统一落 internal_error 并附面向用户的脱敏文案。
package dberr

import (
	"errors"

	"github.com/baibanser/risego/v2/errs"
)

// Wrap 包装数据层/服务层错误：
//   - err 为空返回 nil；
//   - err 已是 *errs.Error（如 db.unique_violation 409、db.deadlock 409、timeout 504、
//     not_found 404、forbidden 403）时，保留其 Code/Status/Meta 与 cause，仅将 Message
//     替换为传入的脱敏文案；
//   - 其余未知错误包装为 internal_error（保留 cause 供日志排查）。
func Wrap(err error, message string) error {
	if err == nil {
		return nil
	}
	var ae *errs.Error
	if errors.As(err, &ae) {
		return ae.WithMessage(message)
	}
	return errs.Wrap(err, "internal_error", message)
}
