// Package auth 提供权限管理控制器（管理员/角色组/规则/管理员日志）。
package auth

import (
	"encoding/json"
	"net/url"
	"strconv"
	"strings"

	"github.com/baibanser/risego/v2"
)

// parseIDsRaw 兼容 {"ids":"1,2"}、{"ids":[1,2]}、{"ids":1} 三种写法。
func parseIDsRaw(raw json.RawMessage) []int64 {
	s := strings.TrimSpace(string(raw))
	if s == "" || s == "null" {
		return nil
	}
	var arr []any
	dec := json.NewDecoder(strings.NewReader(s))
	dec.UseNumber()
	if err := dec.Decode(&arr); err == nil {
		out := make([]int64, 0, len(arr))
		for _, item := range arr {
			switch v := item.(type) {
			case json.Number:
				if n, err := v.Int64(); err == nil && n > 0 {
					out = append(out, n)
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
	var num json.Number
	decNum := json.NewDecoder(strings.NewReader(s))
	decNum.UseNumber()
	if err := decNum.Decode(&num); err == nil {
		if n, err := num.Int64(); err == nil && n > 0 {
			return []int64{n}
		}
	}
	return nil
}

// parseParamsRaw 解析 multi 的 params：支持 form 串 "ismenu=1&status=normal" 或 JSON 对象。
func parseParamsRaw(raw json.RawMessage) map[string]any {
	s := strings.TrimSpace(string(raw))
	if s == "" || s == "null" {
		return nil
	}
	if strings.HasPrefix(s, "{") {
		var m map[string]any
		if err := json.Unmarshal(raw, &m); err == nil {
			return m
		}
		return nil
	}
	var str string
	if err := json.Unmarshal(raw, &str); err == nil {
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

// requestID 优先取查询参数 id，其次取 body 中的 id。
func requestID(c *risego.Context, bodyID int64) int64 {
	if qid := c.QueryInt64("id", 0); qid > 0 {
		return qid
	}
	return bodyID
}
