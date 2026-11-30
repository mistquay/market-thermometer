package main

import (
	"testing"
	"time"
)

func TestPMEvalBounds(t *testing.T) {
	start := time.Date(2026, 11, 30, 15, 45, 0, 0, time.UTC)
	end := start.Add(14 * 24 * time.Hour)
	now := end.Add(72 * time.Hour)
	tests := []struct {
		name       string
		from, to   string
		days       int
		start, end int64
		invalid    bool
	}{
		{name: "explicit interval", from: "2026-11-30T23:45:00+08:00", to: "2026-12-14T23:45:00+08:00", days: 1, start: start.UnixMilli(), end: end.UnixMilli() - 1},
		{name: "submillisecond bounds", from: "2026-11-30T23:45:00.0001+08:00", to: "2026-12-14T23:45:00.0001+08:00", start: start.UnixMilli() + 1, end: end.UnixMilli()},
		{name: "days before fixed end", to: "2026-12-14T23:45:00+08:00", days: 14, start: start.UnixMilli(), end: end.UnixMilli() - 1},
		{name: "days before now", days: 14, start: now.AddDate(0, 0, -14).UnixMilli()},
		{name: "whole history"},
		{name: "equal bounds", from: "2026-12-14T23:45:00+08:00", to: "2026-12-14T23:45:00+08:00", invalid: true},
		{name: "missing timezone", from: "2026-12-14T23:45:00", invalid: true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			from, to, err := pmEvalBounds(tc.from, tc.to, tc.days, now)
			if (err != nil) != tc.invalid || from != tc.start || to != tc.end {
				t.Fatalf("got %d %d %v, want %d %d, invalid %v", from, to, err, tc.start, tc.end, tc.invalid)
			}
		})
	}
}
