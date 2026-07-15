package controller

import (
	"testing"
	"time"
)

func TestParseCron(t *testing.T) {
	tests := []struct {
		expr    string
		isValid bool
	}{
		{"* * * * *", true},
		{"*/5 * * * *", true},
		{"0 2 * * 5", true}, // Friday 02:00
		{"0 3 * * *", true}, // Daily 03:00
		{"1,2 3-5 * * *", true},
		{"* * * *", false}, // too few fields
		{"* * * * * *", false}, // too many fields
		{"60 * * * *", false}, // invalid minute
		{"* 24 * * *", false}, // invalid hour
		{"* * 0 * *", false}, // invalid dom (1-31)
		{"* * * 13 *", false}, // invalid month
		{"* * * * 8", false}, // invalid dow (0-6)
	}

	for _, tc := range tests {
		_, err := ParseCron(tc.expr)
		if (err == nil) != tc.isValid {
			t.Errorf("ParseCron(%q) expected validity: %v, got error: %v", tc.expr, tc.isValid, err)
		}
	}
}

func TestCronMatchAndNextTrigger(t *testing.T) {
	// Schedule: every 5 minutes
	sched, err := ParseCron("*/5 * * * *")
	if err != nil {
		t.Fatalf("failed to parse: %v", err)
	}

	now := time.Date(2026, 7, 15, 12, 0, 0, 0, time.UTC)
	if !sched.Match(now) {
		t.Errorf("expected match at 12:00")
	}

	notMatch := time.Date(2026, 7, 15, 12, 3, 0, 0, time.UTC)
	if sched.Match(notMatch) {
		t.Errorf("did not expect match at 12:03")
	}

	next := sched.NextTriggerTime(now)
	expectedNext := time.Date(2026, 7, 15, 12, 5, 0, 0, time.UTC)
	if !next.Equal(expectedNext) {
		t.Errorf("expected next trigger at 12:05, got %v", next)
	}

	// Schedule: weekly on Friday at 02:00
	// 2026-07-15 is Wednesday. Friday is 2026-07-17
	schedWeekly, err := ParseCron("0 2 * * 5")
	if err != nil {
		t.Fatalf("failed to parse: %v", err)
	}

	nextWeekly := schedWeekly.NextTriggerTime(now)
	expectedWeekly := time.Date(2026, 7, 17, 2, 0, 0, 0, time.UTC)
	if !nextWeekly.Equal(expectedWeekly) {
		t.Errorf("expected weekly trigger at %v, got %v", expectedWeekly, nextWeekly)
	}
}
