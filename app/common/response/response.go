// Package response 提供后台 /admin/api 使用的 FastAdmin 兼容 JSON 包络：
// {code:1|0, msg, data, url, wait}。业务失败统一 HTTP 200 + code=0（仅未捕获异常/限流/CSRF 走 4xx/5xx）。
package response

import (
	"errors"

	"github.com/baibanser/risego/v2"
	"github.com/baibanser/risego/v2/errs"
)

const defaultWait = 3

// envelope 是 FastAdmin 协议响应体。
type envelope struct {
	Code int    `json:"code"`
	Msg  string `json:"msg"`
	Data any    `json:"data"`
	URL  any    `json:"url"`
	Wait int    `json:"wait"`
}

func write(c *risego.Context, code int, msg string, data any, url any, wait int) error {
	if wait <= 0 {
		wait = defaultWait
	}
	c.Response().Header().Set("Content-Type", "application/json; charset=utf-8")
	c.Response().Header().Set("Cache-Control", "no-store")
	c.Response().SetBody(mustJSON(envelope{Code: code, Msg: msg, Data: data, URL: url, Wait: wait}))
	return nil
}

// Success 返回成功包络（wait=3）。
func Success(c *risego.Context, msg string, data any) error {
	return write(c, 1, msg, data, nil, defaultWait)
}

// SuccessURL 返回带跳转地址的成功包络；wait<=0 时使用默认 3。
func SuccessURL(c *risego.Context, msg string, data any, url any, wait int) error {
	return write(c, 1, msg, data, url, wait)
}

// Fail 返回业务失败包络（HTTP 200）。
func Fail(c *risego.Context, msg string) error {
	return write(c, 0, msg, nil, nil, defaultWait)
}

// FailURL 返回带跳转地址的失败包络。
func FailURL(c *risego.Context, msg string, url any) error {
	return write(c, 0, msg, nil, url, defaultWait)
}

// FailData 返回带附加 data 的失败包络（如表单字段错误）。
func FailData(c *risego.Context, msg string, data any) error {
	return write(c, 0, msg, data, nil, defaultWait)
}

// FailField 返回字段级错误：前端可据 data.field 定位表单控件。
func FailField(c *risego.Context, msg, field string) error {
	return write(c, 0, msg, map[string]any{"field": field}, nil, defaultWait)
}

// MessageFor 把内部错误映射为不泄漏实现细节的用户文案。
func MessageFor(err error) string {
	if err == nil {
		return "操作失败"
	}
	var e *errs.Error
	if errors.As(err, &e) {
		if e.Code == "internal_error" || e.Message == "" {
			return "操作失败"
		}
		return e.Message
	}
	return "操作失败"
}

// Error 按内部错误返回失败包络（内部错误不暴露堆栈或底层文本）。
func Error(c *risego.Context, err error) error {
	return Fail(c, MessageFor(err))
}
