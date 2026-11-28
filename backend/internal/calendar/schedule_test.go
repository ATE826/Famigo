package calendar

import (
	"testing"
	"time"
)

func instant(s string) time.Time { v, _ := time.Parse(time.RFC3339, s); return v }
func TestOccurrences(t *testing.T) {
	tests := []struct {
		name, start, from, to string
		rule                  Rule
		want                  int
	}{
		{"daily", "2026-01-01T09:00:00Z", "2026-01-01T00:00:00Z", "2026-01-04T00:00:00Z", Rule{Frequency: "daily", Interval: 1, TimeZone: "UTC"}, 3},
		{"two weeks weekdays", "2026-01-05T09:00:00Z", "2026-01-05T00:00:00Z", "2026-02-02T00:00:00Z", Rule{Frequency: "weekly", Interval: 2, Weekdays: []int{1, 3}, TimeZone: "UTC"}, 4},
		{"monthly31 skips short months", "2026-01-31T09:00:00Z", "2026-01-01T00:00:00Z", "2026-04-01T00:00:00Z", Rule{Frequency: "monthly", Interval: 1, TimeZone: "UTC"}, 2},
		{"until inclusive", "2026-01-01T09:00:00Z", "2026-01-01T00:00:00Z", "2026-02-01T00:00:00Z", Rule{Frequency: "daily", Interval: 1, Until: "2026-01-03", TimeZone: "UTC"}, 3},
		{"leap year", "2024-02-29T09:00:00Z", "2025-01-01T00:00:00Z", "2029-01-01T00:00:00Z", Rule{Frequency: "yearly", Interval: 1, TimeZone: "UTC"}, 1},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := occurrences(Event{StartsAt: instant(tc.start), Recurrence: tc.rule}, instant(tc.from), instant(tc.to))
			if len(got) != tc.want {
				t.Fatalf("got %v want %d", got, tc.want)
			}
		})
	}
}
func TestScheduleValidation(t *testing.T) {
	for _, n := range []int{30, 60, 120, 1440, 2880, 10080} {
		if err := validateSchedule(Rule{}, &n, time.Now()); err != nil {
			t.Fatal(err)
		}
	}
	bad := 10
	if validateSchedule(Rule{}, &bad, time.Now()) == nil {
		t.Fatal("bad reminder accepted")
	}
	if validateSchedule(Rule{Frequency: "daily", Interval: 0, TimeZone: "UTC"}, nil, time.Now()) == nil {
		t.Fatal("zero interval accepted")
	}
}
