package holidays

import (
	"testing"
	"time"
)

func TestRegions(t *testing.T) {
	got := Regions()
	if len(got) != 8 {
		t.Fatalf("got %d regions, want 8", len(got))
	}
	for _, r := range got {
		if !ValidRegion(r.Code) {
			t.Errorf("ValidRegion(%q) = false", r.Code)
		}
	}
	if ValidRegion("") || ValidRegion("AU-XX") {
		t.Error("unknown regions reported valid")
	}
	// The returned slice is a copy.
	got[0].Code = "changed"
	if Regions()[0].Code == "changed" {
		t.Error("Regions() exposes its backing array")
	}
}

func TestCalendar(t *testing.T) {
	// A date carrying a time of day and zone still matches its calendar day.
	melbourne := time.FixedZone("AEDT", 11*60*60)
	cal := NewCalendar([]Holiday{
		{Date: time.Date(2026, time.December, 25, 0, 0, 0, 0, time.UTC), Name: "Christmas Day"},
		{Date: time.Date(2027, time.January, 1, 9, 30, 0, 0, melbourne), Name: "New Year's Day"},
	})
	if got := cal.Name(2026, time.December, 25); got != "Christmas Day" {
		t.Errorf("25 Dec = %q", got)
	}
	if got := cal.Name(2027, time.January, 1); got != "New Year's Day" {
		t.Errorf("1 Jan = %q", got)
	}
	if got := cal.Name(2026, time.December, 24); got != "" {
		t.Errorf("24 Dec = %q, want none", got)
	}
	var none Calendar
	if got := none.Name(2026, time.December, 25); got != "" {
		t.Errorf("nil calendar = %q, want none", got)
	}
}
