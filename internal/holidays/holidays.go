// Package holidays describes the public holidays Officetracker can prefill:
// the regions a user can pick, and the shape of a holiday.
//
// The dates themselves live in the public_holidays database table; nothing
// here works a date out.
package holidays

import "time"

// Region is a jurisdiction whose public holidays can be prefilled.
type Region struct {
	// Code is the ISO 3166-2 code, e.g. "AU-VIC".
	Code string `json:"code"`
	// Name is the display name, e.g. "Victoria".
	Name string `json:"name"`
}

// Holiday is a single public holiday.
type Holiday struct {
	// Date is midnight UTC on the day of the holiday.
	Date time.Time
	Name string
}

var regions = []Region{
	{Code: "AU-ACT", Name: "Australian Capital Territory"},
	{Code: "AU-NSW", Name: "New South Wales"},
	{Code: "AU-NT", Name: "Northern Territory"},
	{Code: "AU-QLD", Name: "Queensland"},
	{Code: "AU-SA", Name: "South Australia"},
	{Code: "AU-TAS", Name: "Tasmania"},
	{Code: "AU-VIC", Name: "Victoria"},
	{Code: "AU-WA", Name: "Western Australia"},
}

// Regions returns the supported regions in display order.
func Regions() []Region {
	out := make([]Region, len(regions))
	copy(out, regions)
	return out
}

// ValidRegion reports whether code is a supported region.
func ValidRegion(code string) bool {
	for _, r := range regions {
		if r.Code == code {
			return true
		}
	}
	return false
}

// Calendar looks up holidays by date.
type Calendar map[time.Time]string

// NewCalendar indexes a list of holidays by date.
func NewCalendar(list []Holiday) Calendar {
	c := make(Calendar, len(list))
	for _, h := range list {
		c[dateKey(h.Date.Year(), h.Date.Month(), h.Date.Day())] = h.Name
	}
	return c
}

// Name returns the name of the holiday on the given date, or "" if there is
// none. A nil Calendar has no holidays.
func (c Calendar) Name(year int, month time.Month, day int) string {
	return c[dateKey(year, month, day)]
}

func dateKey(year int, month time.Month, day int) time.Time {
	return time.Date(year, month, day, 0, 0, 0, 0, time.UTC)
}
