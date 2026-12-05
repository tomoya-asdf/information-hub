package hub

import (
	"testing"
	"time"
)

func TestRelativeDateBounds(t *testing.T) {
	now := time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		preset, stamp string
		want          bool
	}{
		{"today", "2026-12-04T15:00:00Z", true},
		{"today", "2026-12-05T00:00:00+09:00", true},
		{"today", "2026-12-04T14:59:59.999Z", false},
		{"today", "2026-12-05T23:59:59.999+09:00", true},
		{"today", "2026-12-05T15:00:00Z", false},
		{"yesterday", "2026-12-04T00:00:00+09:00", true},
		{"yesterday", "2026-12-04T15:00:00Z", false},
		{"last7days", "2026-11-29T00:00:00+09:00", true},
		{"last7days", "2026-11-28T23:59:59+09:00", false},
		{"today", "invalid", false},
	} {
		b, ok := relativeDateBounds(map[string]any{"preset": tc.preset, "timezone": "Asia/Tokyo"}, now)
		if !ok || b.matches(tc.stamp) != tc.want {
			t.Errorf("%s %s: want %v", tc.preset, tc.stamp, tc.want)
		}
	}
	for _, v := range []any{"today", map[string]any{"preset": "today", "timezone": "Invalid/Zone"}, map[string]any{"preset": "unknown", "timezone": "UTC"}} {
		if _, ok := relativeDateBounds(v, now); ok {
			t.Errorf("accepted invalid value: %v", v)
		}
	}
	b, ok := relativeDateBounds(map[string]any{"preset": "today", "timezone": "America/New_York"}, time.Date(2026, 3, 8, 12, 0, 0, 0, time.UTC))
	if !ok || b.end.Sub(b.start) != 23*time.Hour {
		t.Error("DST calendar day should be 23 hours")
	}
}
