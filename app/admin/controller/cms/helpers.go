// Package cms 提供 CMS 后台控制器（薄层：参数绑定、身份注入、协议封装）。
package cms

import (
	"encoding/json"
	"net/url"
	"strconv"
	"strings"

	adminservice "github.com/baibanser/modra/app/admin/service"
	domain "github.com/baibanser/modra/app/common/cms"
	"github.com/baibanser/risego/v2"
)

// actorFrom 从请求上下文提取管理员身份。
func actorFrom(c *risego.Context) (domain.Actor, bool) {
	id := adminservice.IdentityFrom(c)
	if id == nil || id.Admin == nil {
		return domain.Actor{}, false
	}
	super := id.Access != nil && id.Access.Super
	return domain.Actor{AdminID: id.Admin.ID, Super: super}, true
}

// scopeFrom 计算当前管理员的栏目授权范围。
func scopeFrom(c *risego.Context, svc *domain.Service) (*domain.Scope, bool, error) {
	actor, ok := actorFrom(c)
	if !ok {
		return nil, false, nil
	}
	sc, err := svc.LoadChannelScope(c.Request().Context(), actor)
	if err != nil {
		return nil, true, err
	}
	return sc, true, nil
}

// parseIDList 解析 ids（JSON 数组或逗号串）。
func parseIDList(raw json.RawMessage) []int64 {
	s := strings.TrimSpace(string(raw))
	if s == "" || s == "null" {
		return nil
	}
	var nums []json.Number
	dec := json.NewDecoder(strings.NewReader(s))
	dec.UseNumber()
	if err := dec.Decode(&nums); err == nil {
		out := make([]int64, 0, len(nums))
		for _, n := range nums {
			if v, err := n.Int64(); err == nil && v > 0 {
				out = append(out, v)
			}
		}
		return out
	}
	var arr []any
	if err := json.Unmarshal(raw, &arr); err == nil {
		out := make([]int64, 0, len(arr))
		for _, it := range arr {
			switch v := it.(type) {
			case float64:
				if v > 0 {
					out = append(out, int64(v))
				}
			case string:
				if n, err := strconv.ParseInt(strings.TrimSpace(v), 10, 64); err == nil && n > 0 {
					out = append(out, n)
				}
			}
		}
		return out
	}
	var str string
	if err := json.Unmarshal(raw, &str); err == nil {
		out := make([]int64, 0)
		for _, p := range strings.Split(str, ",") {
			if n, err := strconv.ParseInt(strings.TrimSpace(p), 10, 64); err == nil && n > 0 {
				out = append(out, n)
			}
		}
		return out
	}
	return nil
}

// parseMultiParams 解析 FastAdmin 批量更新参数：JSON 对象或 URL 编码/POST 串。
func parseMultiParams(raw json.RawMessage) map[string]any {
	out := map[string]any{}
	s := strings.TrimSpace(string(raw))
	if s == "" || s == "null" {
		return out
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err == nil {
		// JSON 数字可能为 float64；保留原值由服务层转换。
		return m
	}
	var str string
	if err := json.Unmarshal(raw, &str); err == nil {
		if vals, err := url.ParseQuery(str); err == nil {
			for k, vs := range vals {
				if len(vs) > 0 {
					out[k] = vs[0]
				}
			}
			return out
		}
	}
	return out
}

// parseIDSlice 解析 JSON 数组形式的 []int64（用于授权栏目等）。
func parseIDSlice(raw json.RawMessage) []int64 {
	return parseIDList(raw)
}

func itoa64(n int64) string { return strconv.FormatInt(n, 10) }
