package store

import (
	"testing"
	"time"
)

func TestFormatSlotHuman_RestaurantLocalTime(t *testing.T) {
	// 2026-12-29 00:00:00 UTC is Mon Dec 28, 2026 at 7:00 PM EST (America/New_York).
	utc := time.Date(2026, 12, 29, 0, 0, 0, 0, time.UTC)
	got := FormatSlotHuman(utc)
	want := "Mon Dec 28 at 7:00 PM EST"
	if got != want {
		t.Fatalf("FormatSlotHuman(%s) = %q, want %q", utc.Format(time.RFC3339), got, want)
	}
}
