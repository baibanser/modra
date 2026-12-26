package cms

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"
)

var cmsLoc = func() *time.Location {
	if loc, err := time.LoadLocation("Asia/Shanghai"); err == nil {
		return loc
	}
	return time.FixedZone("Asia/Shanghai", 8*3600)
}()

const (
	dateTimeLayout = "2006-01-02 15:04:05"
	dateLayout     = "2006-01-02"
	timeLayout     = "15:04:05"
)

// parseInputTime 解析前端提交的时间：支持时间戳（秒）、标准字符串与 datetime-local。
func parseInputTime(raw string) (time.Time, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return time.Time{}, nil
	}
	if n, err := strconv.ParseInt(s, 10, 64); err == nil {
		return time.Unix(n, 0).In(cmsLoc), nil
	}
	for _, layout := range []string{dateTimeLayout, "2006-01-02T15:04:05", "2006-01-02T15:04", "2006-01-02 15:04", dateLayout} {
		if t, err := time.ParseInLocation(layout, s, cmsLoc); err == nil {
			return t, nil
		}
	}
	if t, err := time.Parse(time.RFC3339, s); err == nil {
		return t, nil
	}
	return time.Time{}, errBadTime(s)
}

// formatTime 返回站点时区的可读时间。
func formatTime(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.In(cmsLoc).Format(dateTimeLayout)
}

// formatTimePtr 返回指针时间字符串。
func formatTimePtr(t *time.Time) string {
	if t == nil || t.IsZero() {
		return ""
	}
	return formatTime(*t)
}

// nowLocal 返回站点时区当前时间。
func nowLocal() time.Time { return time.Now().In(cmsLoc) }

// trimFields 去除切片空白（内部辅助）。
func trimFields(in []string) []string {
	out := make([]string, 0, len(in))
	for _, s := range in {
		if v := strings.TrimSpace(s); v != "" {
			out = append(out, v)
		}
	}
	return out
}

// splitCSV 拆分逗号串并去重保序。
func splitCSV(raw string) []string {
	parts := strings.Split(raw, ",")
	seen := map[string]bool{}
	out := make([]string, 0, len(parts))
	for _, p := range trimFields(parts) {
		if seen[p] {
			continue
		}
		seen[p] = true
		out = append(out, p)
	}
	return out
}

// validateStatus 校验内容状态。
func validArchivesStatus(s string) bool {
	switch s {
	case ArchivesStatusNormal, ArchivesStatusHidden, ArchivesStatusDraft,
		ArchivesStatusPrepare, ArchivesStatusRejected, ArchivesStatusPulloff:
		return true
	}
	return false
}

type timeParseError struct{ raw string }

func (e timeParseError) Error() string { return "无法解析时间：" + e.raw }

func errBadTime(raw string) error { return timeParseError{raw: raw} }

func itoa64(n int64) string { return strconv.FormatInt(n, 10) }

// formatAnyTime 将 time.Time 值格式化为站点时间字符串，其余原样返回。
func formatAnyTime(v any) any {
	switch t := v.(type) {
	case time.Time:
		return formatTime(t)
	case *time.Time:
		return formatTimePtr(t)
	}
	return v
}

// toInt64 把 JSON/表单值宽松转为 int64。
func toInt64(v any) int64 {
	switch x := v.(type) {
	case int:
		return int64(x)
	case int64:
		return x
	case int32:
		return int64(x)
	case float64:
		return int64(x)
	case json.Number:
		if n, err := x.Int64(); err == nil {
			return n
		}
	case string:
		s := strings.TrimSpace(x)
		if n, err := strconv.ParseInt(s, 10, 64); err == nil {
			return n
		}
		if f, err := strconv.ParseFloat(s, 64); err == nil {
			return int64(f)
		}
	case bool:
		if x {
			return 1
		}
		return 0
	}
	return 0
}

// toString 把任意值转为字符串。
func toString(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case []byte:
		return string(x)
	case nil:
		return ""
	default:
		return fmt.Sprint(x)
	}
}
