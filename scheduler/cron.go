package scheduler

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"
)

type cronField struct {
	values   map[int]bool
	wildcard bool
}

type cronSpec struct {
	minutes []int
	hours   []int
	dom     cronField
	month   cronField
	dow     cronField
}

func parseCron(expr string) (*cronSpec, error) {
	fields := strings.Fields(expr)
	if len(fields) != 5 {
		return nil, fmt.Errorf("scheduler: cron expression must have 5 fields, got %d", len(fields))
	}
	minute, err := parseField(fields[0], 0, 59, false)
	if err != nil {
		return nil, fmt.Errorf("scheduler: minute: %w", err)
	}
	hour, err := parseField(fields[1], 0, 23, false)
	if err != nil {
		return nil, fmt.Errorf("scheduler: hour: %w", err)
	}
	dom, err := parseField(fields[2], 1, 31, false)
	if err != nil {
		return nil, fmt.Errorf("scheduler: day of month: %w", err)
	}
	month, err := parseField(fields[3], 1, 12, false)
	if err != nil {
		return nil, fmt.Errorf("scheduler: month: %w", err)
	}
	dow, err := parseField(fields[4], 0, 7, true)
	if err != nil {
		return nil, fmt.Errorf("scheduler: day of week: %w", err)
	}
	return &cronSpec{
		minutes: sortedValues(minute.values),
		hours:   sortedValues(hour.values),
		dom:     dom,
		month:   month,
		dow:     dow,
	}, nil
}

func parseField(field string, min, max int, sundayWrap bool) (cronField, error) {
	out := cronField{values: make(map[int]bool)}
	if field == "*" {
		out.wildcard = true
		for v := min; v <= max; v++ {
			addValue(&out, v, sundayWrap)
		}
		return out, nil
	}
	for _, part := range strings.Split(field, ",") {
		if part == "" {
			return cronField{}, fmt.Errorf("empty list item in %q", field)
		}
		step := 1
		base := part
		if idx := strings.IndexByte(part, '/'); idx >= 0 {
			base = part[:idx]
			rawStep := part[idx+1:]
			parsed, err := strconv.Atoi(rawStep)
			if err != nil || parsed <= 0 {
				return cronField{}, fmt.Errorf("invalid step %q", part)
			}
			step = parsed
		}
		var start, end int
		switch {
		case base == "*":
			start, end = min, max
		case strings.Contains(base, "-"):
			bounds := strings.SplitN(base, "-", 2)
			s, err1 := strconv.Atoi(bounds[0])
			e, err2 := strconv.Atoi(bounds[1])
			if err1 != nil || err2 != nil {
				return cronField{}, fmt.Errorf("invalid range %q", part)
			}
			start, end = s, e
		default:
			n, err := strconv.Atoi(base)
			if err != nil {
				return cronField{}, fmt.Errorf("invalid value %q", part)
			}
			start = n
			if strings.Contains(part, "/") {
				end = max
			} else {
				end = n
			}
		}
		if start < min || end > max || start > end {
			return cronField{}, fmt.Errorf("value out of range %q", part)
		}
		for v := start; v <= end; v += step {
			addValue(&out, v, sundayWrap)
		}
	}
	if len(out.values) == 0 {
		return cronField{}, fmt.Errorf("empty field %q", field)
	}
	return out, nil
}

func addValue(field *cronField, value int, sundayWrap bool) {
	if sundayWrap && value == 7 {
		value = 0
	}
	field.values[value] = true
}

func sortedValues(values map[int]bool) []int {
	out := make([]int, 0, len(values))
	for v := range values {
		out = append(out, v)
	}
	sort.Ints(out)
	return out
}

// Next returns the next time strictly after from that matches the 5-field cron
// expression (minute hour day-of-month month day-of-week). It uses from's
// location.
func Next(spec string, from time.Time) (time.Time, error) {
	parsed, err := parseCron(spec)
	if err != nil {
		return time.Time{}, err
	}
	return parsed.next(from)
}

func (c *cronSpec) next(from time.Time) (time.Time, error) {
	loc := from.Location()
	base := from.Truncate(time.Minute).Add(time.Minute)
	day := time.Date(base.Year(), base.Month(), base.Day(), 0, 0, 0, 0, loc)
	for offset := 0; offset < 366*5; offset++ {
		y, m, d := day.Date()
		if c.month.values[int(m)] && c.dayMatches(d, day.Weekday()) {
			for _, h := range c.hours {
				for _, min := range c.minutes {
					candidate := time.Date(y, m, d, h, min, 0, 0, loc)
					if candidate.Before(base) {
						continue
					}
					if candidate.Hour() != h || candidate.Minute() != min {
						continue
					}
					return candidate, nil
				}
			}
		}
		day = day.AddDate(0, 0, 1)
	}
	return time.Time{}, fmt.Errorf("scheduler: cron expression has no occurrence within 5 years")
}

func (c *cronSpec) dayMatches(dayOfMonth int, weekday time.Weekday) bool {
	domMatch := c.dom.values[dayOfMonth]
	dowMatch := c.dow.values[int(weekday)]
	switch {
	case c.dom.wildcard && c.dow.wildcard:
		return true
	case c.dom.wildcard:
		return dowMatch
	case c.dow.wildcard:
		return domMatch
	default:
		return domMatch || dowMatch
	}
}
