// Package user 提供会员管理后台控制器（薄封装，领域逻辑在 app/common/service）。
package user

import (
	"encoding/json"
	"net/url"
	"strconv"
	"strings"
)

func parseIDs(raw json.RawMessage) []int64 {
	s := strings.TrimSpace(string(raw))
	if s == "" || s == "null" {
		return nil
	}
	var arr []any
	if err := json.Unmarshal(raw, &arr); err == nil {
		out := make([]int64, 0, len(arr))
		for _, it := range arr {
			if n, ok := it.(float64); ok && n > 0 {
				out = append(out, int64(n))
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

func parseParams(raw json.RawMessage) map[string]any {
	s := strings.TrimSpace(string(raw))
	if s == "" || s == "null" {
		return nil
	}
	if strings.HasPrefix(s, "{") {
		var m map[string]any
		if json.Unmarshal(raw, &m) == nil {
			return m
		}
		return nil
	}
	var str string
	if json.Unmarshal(raw, &str) == nil {
		vals, err := url.ParseQuery(str)
		if err != nil {
			return nil
		}
		out := make(map[string]any, len(vals))
		for k := range vals {
			out[k] = vals.Get(k)
		}
		return out
	}
	return nil
}
