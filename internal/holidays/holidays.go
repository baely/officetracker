// Package holidays computes public holidays for the regions Officetracker can
// prefill them for: currently the Australian states and territories.
//
// Dates are derived from each jurisdiction's holiday rules rather than a
// downloaded list, so they are available for any year without a data refresh.
// Only holidays that give a full day off across the whole state or territory
// are included: part-day holidays (Christmas Eve, New Year's Eve), regional
// holidays (show days, Royal Hobart Regatta) and industry-specific ones (the
// NSW bank holiday, Tasmania's Easter Tuesday) are left out.
//
// The rules follow the legislation in force from 2019 onwards, including the
// changes already announced for later years, and are checked in the tests
// against the lists governments published for 2019-2029. A few dates are
// proclaimed year by year (Victoria's Friday before the AFL Grand Final,
// Western Australia's King's Birthday and Show Day); those use the usual rule
// plus a table of the years that departed from it.
//
// A holiday is always marked on its actual date, even where a jurisdiction
// formally moves a weekend holiday to the following Monday rather than adding
// one. Australia Day is the exception: it is observed on the Monday only.
package holidays

import (
	"sort"
	"strings"
	"time"
)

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

const (
	act = "AU-ACT"
	nsw = "AU-NSW"
	nt  = "AU-NT"
	qld = "AU-QLD"
	sa  = "AU-SA"
	tas = "AU-TAS"
	vic = "AU-VIC"
	wa  = "AU-WA"
)

var regions = []Region{
	{Code: act, Name: "Australian Capital Territory"},
	{Code: nsw, Name: "New South Wales"},
	{Code: nt, Name: "Northern Territory"},
	{Code: qld, Name: "Queensland"},
	{Code: sa, Name: "South Australia"},
	{Code: tas, Name: "Tasmania"},
	{Code: vic, Name: "Victoria"},
	{Code: wa, Name: "Western Australia"},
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

// ForYear returns the public holidays in the given region and calendar year,
// in date order. Two holidays that fall on the same day are merged into one
// entry. An unknown region has no holidays.
func ForYear(region string, year int) []Holiday {
	if !ValidRegion(region) {
		return nil
	}

	c := &calendar{year: year, names: make(map[time.Time][]string)}
	c.common(region)
	switch region {
	case act:
		c.add(nthWeekday(year, time.March, time.Monday, 2), "Canberra Day")
		c.add(onOrAfter(date(year, time.May, 27), time.Monday), "Reconciliation Day")
		c.add(nthWeekday(year, time.June, time.Monday, 2), sovereignsBirthday(year))
		c.add(nthWeekday(year, time.October, time.Monday, 1), "Labour Day")
	case nsw:
		c.add(nthWeekday(year, time.June, time.Monday, 2), sovereignsBirthday(year))
		c.add(nthWeekday(year, time.October, time.Monday, 1), "Labour Day")
	case nt:
		c.add(nthWeekday(year, time.May, time.Monday, 1), "May Day")
		c.add(nthWeekday(year, time.June, time.Monday, 2), sovereignsBirthday(year))
		c.add(nthWeekday(year, time.August, time.Monday, 1), "Picnic Day")
	case qld:
		c.add(nthWeekday(year, time.May, time.Monday, 1), "Labour Day")
		c.add(nthWeekday(year, time.October, time.Monday, 1), sovereignsBirthday(year))
	case sa:
		c.add(nthWeekday(year, time.March, time.Monday, 2), "Adelaide Cup Day")
		c.add(nthWeekday(year, time.June, time.Monday, 2), sovereignsBirthday(year))
		c.add(nthWeekday(year, time.October, time.Monday, 1), "Labour Day")
	case tas:
		c.add(nthWeekday(year, time.March, time.Monday, 2), "Eight Hours Day")
		c.add(nthWeekday(year, time.June, time.Monday, 2), sovereignsBirthday(year))
	case vic:
		c.add(nthWeekday(year, time.March, time.Monday, 2), "Labour Day")
		c.add(nthWeekday(year, time.June, time.Monday, 2), sovereignsBirthday(year))
		c.add(aflGrandFinalFriday(year), "Friday before the AFL Grand Final")
		c.add(nthWeekday(year, time.November, time.Tuesday, 1), "Melbourne Cup")
	case wa:
		c.western()
	}

	out := make([]Holiday, 0, len(c.names))
	for d, names := range c.names {
		out = append(out, Holiday{Date: d, Name: strings.Join(names, " / ")})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Date.Before(out[j].Date) })
	return out
}

// ByMonth returns the holidays of ForYear indexed by month (1-12) and day of
// month, which is how attendance state is keyed.
func ByMonth(region string, year int) map[int]map[int]string {
	out := make(map[int]map[int]string)
	for _, h := range ForYear(region, year) {
		month := int(h.Date.Month())
		if out[month] == nil {
			out[month] = make(map[int]string)
		}
		out[month][h.Date.Day()] = h.Name
	}
	return out
}

// calendar collects the holidays of one region and year.
type calendar struct {
	year  int
	names map[time.Time][]string
}

func (c *calendar) add(d time.Time, name string) {
	if d.Year() != c.year {
		return
	}
	for _, existing := range c.names[d] {
		if existing == name {
			return
		}
	}
	c.names[d] = append(c.names[d], name)
}

// common adds the holidays every state and territory observes, with each
// jurisdiction's rules for when they land on a weekend.
func (c *calendar) common(region string) {
	year := c.year

	// New Year's Day: a weekend 1 January adds the following Monday.
	newYear := date(year, time.January, 1)
	c.add(newYear, "New Year's Day")
	if isWeekend(newYear) {
		c.add(onOrAfter(newYear, time.Monday), "New Year's Day (additional day)")
	}

	// Australia Day moves to the following Monday when it is on a weekend.
	c.add(weekdayOrNextMonday(date(year, time.January, 26)), "Australia Day")

	easter := easterSunday(year)
	c.add(easter.AddDate(0, 0, -2), "Good Friday")
	if from, ok := easterSaturdayFrom[region]; ok && year >= from {
		c.add(easter.AddDate(0, 0, -1), "Easter Saturday")
	}
	if from, ok := easterSundayFrom[region]; ok && year >= from {
		c.add(easter, "Easter Sunday")
	}
	c.add(easter.AddDate(0, 0, 1), "Easter Monday")

	// Anzac Day: whether a weekend adds the following Monday depends on the
	// jurisdiction.
	anzac := date(year, time.April, 25)
	c.add(anzac, "Anzac Day")
	if isWeekend(anzac) && anzacAdditionalDay(region, year, anzac.Weekday()) {
		c.add(onOrAfter(anzac, time.Monday), "Anzac Day (additional day)")
	}

	// Christmas Day and Boxing Day: each one that lands on a weekend adds the
	// next weekday that is not already a holiday.
	boxingName := "Boxing Day"
	if region == sa {
		boxingName = "Proclamation Day"
	}
	christmas := date(year, time.December, 25)
	boxing := date(year, time.December, 26)
	c.add(christmas, "Christmas Day")
	c.add(boxing, boxingName)
	switch christmas.Weekday() {
	case time.Friday: // Boxing Day on Saturday
		c.add(date(year, time.December, 28), boxingName+" (additional day)")
	case time.Saturday: // both on the weekend
		c.add(date(year, time.December, 27), "Christmas Day (additional day)")
		c.add(date(year, time.December, 28), boxingName+" (additional day)")
	case time.Sunday: // Boxing Day on Monday
		c.add(date(year, time.December, 27), "Christmas Day (additional day)")
	}

	for _, h := range oneOffs {
		if h.Date.Year() == year {
			c.add(h.Date, h.Name)
		}
	}
}

// western adds Western Australia's own holidays. The state rearranged them
// from 2028: Labour Day and the King's Birthday moved to line up with other
// states, Western Australia Day moved to November, and Show Day was added.
func (c *calendar) western() {
	year := c.year
	if year < 2028 {
		c.add(nthWeekday(year, time.March, time.Monday, 1), "Labour Day")
		c.add(nthWeekday(year, time.June, time.Monday, 1), "Western Australia Day")
		c.add(proclaimed(waSovereignsBirthdays, year, lastWeekday(year, time.September, time.Monday)), sovereignsBirthday(year))
		return
	}
	c.add(proclaimed(waLabourDays, year, nthWeekday(year, time.March, time.Monday, 2)), "Labour Day")
	c.add(nthWeekday(year, time.June, time.Monday, 2), sovereignsBirthday(year))
	c.add(lastWeekday(year, time.September, time.Monday), "Show Day")
	c.add(nthWeekday(year, time.November, time.Monday, 2), "Western Australia Day")
}

// easterSaturdayFrom is the first year the Saturday after Good Friday was a
// public holiday in each jurisdiction that has it. Tasmania does not.
var easterSaturdayFrom = map[string]int{
	act: 0,
	nsw: 0,
	nt:  0,
	qld: 0,
	sa:  0,
	vic: 0,
	wa:  2028,
}

// easterSundayFrom is the first year Easter Sunday was a public holiday in
// each jurisdiction.
var easterSundayFrom = map[string]int{
	act: 2016,
	nsw: 2011,
	nt:  2023,
	qld: 2017,
	sa:  2024,
	tas: 2027,
	vic: 2016,
	wa:  2022,
}

// anzacAdditionalDay reports whether a jurisdiction adds the following Monday
// when Anzac Day falls on the given weekend day.
func anzacAdditionalDay(region string, year int, weekday time.Weekday) bool {
	switch region {
	case wa:
		return true
	case act:
		return year >= 2020
	case nsw:
		// Declared for these two years only.
		return year == 2026 || year == 2027
	case nt, qld:
		return weekday == time.Sunday
	case sa:
		// The Public Holidays Act 2023 dropped the substitute day.
		return weekday == time.Sunday && year < 2024
	}
	return false
}

// oneOffs are holidays declared for a single occasion nationwide.
var oneOffs = []Holiday{
	{Date: date(2022, time.September, 22), Name: "National Day of Mourning"},
}

// sovereignsBirthday names the monarch's birthday holiday for a year.
func sovereignsBirthday(year int) string {
	if year >= 2023 {
		return "King's Birthday"
	}
	return "Queen's Birthday"
}

// aflGrandFinalFriday is Victoria's holiday on the day before the AFL Grand
// Final. The date is proclaimed once the fixture is set; the final is normally
// played on the last Saturday of September.
func aflGrandFinalFriday(year int) time.Time {
	return proclaimed(aflGrandFinalFridays, year, lastWeekday(year, time.September, time.Saturday).AddDate(0, 0, -1))
}

var aflGrandFinalFridays = map[int]time.Time{
	2020: date(2020, time.October, 23), // season delayed by COVID-19
}

// waSovereignsBirthdays are the years (before the 2028 move to June) Western
// Australia proclaimed its monarch's birthday holiday for a day other than
// the last Monday of September.
var waSovereignsBirthdays = map[int]time.Time{
	2024: date(2024, time.September, 23),
}

// waLabourDays are the years Western Australia's Labour Day departs from the
// second Monday of March.
var waLabourDays = map[int]time.Time{
	2029: date(2029, time.March, 19), // moved for the state election
}

// proclaimed returns the date proclaimed for a year, or usual if that year
// followed the normal rule.
func proclaimed(exceptions map[int]time.Time, year int, usual time.Time) time.Time {
	if d, ok := exceptions[year]; ok {
		return d
	}
	return usual
}

func date(year int, month time.Month, day int) time.Time {
	return time.Date(year, month, day, 0, 0, 0, 0, time.UTC)
}

func isWeekend(d time.Time) bool {
	return d.Weekday() == time.Saturday || d.Weekday() == time.Sunday
}

// weekdayOrNextMonday returns d, or the following Monday if d is on a weekend.
func weekdayOrNextMonday(d time.Time) time.Time {
	if isWeekend(d) {
		return onOrAfter(d, time.Monday)
	}
	return d
}

// onOrAfter returns the first date on or after d that falls on weekday.
func onOrAfter(d time.Time, weekday time.Weekday) time.Time {
	return d.AddDate(0, 0, (int(weekday)-int(d.Weekday())+7)%7)
}

// nthWeekday returns the nth (1-based) given weekday of a month.
func nthWeekday(year int, month time.Month, weekday time.Weekday, n int) time.Time {
	return onOrAfter(date(year, month, 1), weekday).AddDate(0, 0, 7*(n-1))
}

// lastWeekday returns the last given weekday of a month.
func lastWeekday(year int, month time.Month, weekday time.Weekday) time.Time {
	return onOrAfter(date(year, month+1, 1), weekday).AddDate(0, 0, -7)
}

// easterSunday returns the date of Easter Sunday in the Gregorian calendar,
// using the anonymous Gregorian (Meeus/Jones/Butcher) algorithm.
func easterSunday(year int) time.Time {
	a := year % 19
	b, c := year/100, year%100
	d, e := b/4, b%4
	f := (b + 8) / 25
	g := (b - f + 1) / 3
	h := (19*a + b - d - g + 15) % 30
	i, k := c/4, c%4
	l := (32 + 2*e + 2*i - h - k) % 7
	m := (a + 11*h + 22*l) / 451
	month := (h + l - 7*m + 114) / 31
	day := (h+l-7*m+114)%31 + 1
	return date(year, time.Month(month), day)
}
