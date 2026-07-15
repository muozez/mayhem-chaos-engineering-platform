package controller

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

type cronField struct {
	min, max int
	values   map[int]bool
}

func parseField(field string, min, max int) (*cronField, error) {
	cf := &cronField{min: min, max: max, values: make(map[int]bool)}
	if field == "*" {
		for i := min; i <= max; i++ {
			cf.values[i] = true
		}
		return cf, nil
	}

	parts := strings.Split(field, ",")
	for _, part := range parts {
		if strings.HasPrefix(part, "*/") {
			stepStr := strings.TrimPrefix(part, "*/")
			step, err := strconv.Atoi(stepStr)
			if err != nil || step <= 0 {
				return nil, fmt.Errorf("invalid step value %q", part)
			}
			for i := min; i <= max; i += step {
				cf.values[i] = true
			}
		} else if strings.Contains(part, "-") {
			rangeParts := strings.Split(part, "-")
			if len(rangeParts) != 2 {
				return nil, fmt.Errorf("invalid range value %q", part)
			}
			start, err1 := strconv.Atoi(rangeParts[0])
			end, err2 := strconv.Atoi(rangeParts[1])
			if err1 != nil || err2 != nil || start < min || end > max || start > end {
				return nil, fmt.Errorf("invalid range values in %q", part)
			}
			for i := start; i <= end; i++ {
				cf.values[i] = true
			}
		} else {
			val, err := strconv.Atoi(part)
			if max == 6 && val == 7 {
				val = 0 // Sunday can be represented as 7 or 0
			}
			if err != nil || val < min || val > max {
				return nil, fmt.Errorf("invalid field value %q", part)
			}
			cf.values[val] = true
		}
	}
	return cf, nil
}

func (cf *cronField) Match(val int) bool {
	return cf.values[val]
}

type CronSchedule struct {
	min, hour, dom, month, dow *cronField
}

func ParseCron(expr string) (*CronSchedule, error) {
	expr = strings.TrimSpace(expr)
	fields := strings.Fields(expr)
	if len(fields) != 5 {
		return nil, fmt.Errorf("cron expression must have exactly 5 fields, got %d", len(fields))
	}

	min, err := parseField(fields[0], 0, 59)
	if err != nil {
		return nil, fmt.Errorf("invalid minute field: %w", err)
	}
	hour, err := parseField(fields[1], 0, 23)
	if err != nil {
		return nil, fmt.Errorf("invalid hour field: %w", err)
	}
	dom, err := parseField(fields[2], 1, 31)
	if err != nil {
		return nil, fmt.Errorf("invalid day-of-month field: %w", err)
	}
	month, err := parseField(fields[3], 1, 12)
	if err != nil {
		return nil, fmt.Errorf("invalid month field: %w", err)
	}
	dow, err := parseField(fields[4], 0, 6)
	if err != nil {
		return nil, fmt.Errorf("invalid day-of-week field: %w", err)
	}

	return &CronSchedule{min: min, hour: hour, dom: dom, month: month, dow: dow}, nil
}

func (s *CronSchedule) Match(t time.Time) bool {
	return s.min.Match(t.Minute()) &&
		s.hour.Match(t.Hour()) &&
		s.dom.Match(t.Day()) &&
		s.month.Match(int(t.Month())) &&
		s.dow.Match(int(t.Weekday()))
}

func (s *CronSchedule) NextTriggerTime(t time.Time) time.Time {
	curr := t.Truncate(time.Minute).Add(time.Minute)
	limit := t.AddDate(1, 0, 0)
	for curr.Before(limit) {
		if s.Match(curr) {
			return curr
		}
		curr = curr.Add(time.Minute)
	}
	return time.Time{}
}
