package holidays

import (
	"encoding/csv"
	"os"
	"regexp"
	"sort"
	"testing"
	"time"
)

// notStatewide matches entries in the published lists that this package
// deliberately leaves out: part-day, regional and industry-specific holidays.
var notStatewide = regexp.MustCompile(`(?i)christmas eve|new year'?s eve|show|regatta|recreation day|bank holiday|easter tuesday`)

// TestMatchesPublishedLists checks the computed holidays against the lists the
// Australian Government published for 2019-2025.
//
// testdata/au-public-holidays-2019-2025.csv is derived from the "Australian
// Public Holidays Dates Machine Readable Dataset" on data.gov.au, licensed
// under Creative Commons Attribution 3.0 Australia.
func TestMatchesPublishedLists(t *testing.T) {
	f, err := os.Open("testdata/au-public-holidays-2019-2025.csv")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	records, err := csv.NewReader(f).ReadAll()
	if err != nil {
		t.Fatal(err)
	}

	type key struct {
		region string
		year   int
	}
	published := make(map[key]map[string]string)
	for _, rec := range records[1:] {
		day, region, name := rec[0], rec[1], rec[2]
		if notStatewide.MatchString(name) {
			continue
		}
		d, err := time.Parse("2006-01-02", day)
		if err != nil {
			t.Fatalf("bad date %q: %v", day, err)
		}
		k := key{region, d.Year()}
		if published[k] == nil {
			published[k] = make(map[string]string)
		}
		published[k][day] = name
	}

	for _, region := range Regions() {
		for year := 2019; year <= 2025; year++ {
			want := published[key{region.Code, year}]
			if len(want) == 0 {
				t.Errorf("%s %d: no published holidays in testdata", region.Code, year)
				continue
			}
			got := make(map[string]string)
			for _, h := range ForYear(region.Code, year) {
				got[h.Date.Format("2006-01-02")] = h.Name
			}
			for _, day := range sortedKeys(want) {
				if _, ok := got[day]; !ok && !knownOmission[region.Code+" "+day] {
					t.Errorf("%s: missing %s %s (%s)", region.Code, day, weekday(day), want[day])
				}
			}
			for _, day := range sortedKeys(got) {
				if _, ok := want[day]; !ok && !knownAddition[region.Code+" "+day] && day != "2022-09-22" {
					t.Errorf("%s: unexpected %s %s (%s)", region.Code, day, weekday(day), got[day])
				}
			}
		}
	}
}

// knownOmission lists published dates this package leaves out on purpose.
var knownOmission = map[string]bool{
	// South Australia listed the Sunday as well as the Monday it was observed.
	"AU-SA 2020-01-26": true,
}

// knownAddition lists dates this package returns that the dataset lacks. The
// one-off National Day of Mourning (2022-09-22) is missing for every region.
var knownAddition = map[string]bool{
	// Weekend holidays the dataset shows only on the Monday they moved to.
	"AU-ACT 2021-04-25": true,
	"AU-NT 2021-04-25":  true,
	"AU-QLD 2021-04-25": true,
	"AU-SA 2021-04-25":  true,
	"AU-NT 2020-12-26":  true,
	"AU-SA 2020-12-26":  true,
	"AU-TAS 2020-12-26": true,
	"AU-NT 2022-01-01":  true,
	"AU-SA 2022-01-01":  true,
	"AU-TAS 2022-01-01": true,
	// Holidays the dataset was published too early to include: Easter Sunday
	// in the first year WA and SA observed it, and the 2025 AFL Grand Final
	// eve, which was proclaimed after the list came out.
	"AU-WA 2022-04-17":  true,
	"AU-SA 2024-03-31":  true,
	"AU-VIC 2025-09-26": true,
}

// TestLaterYears spot-checks 2026-2029 against the dates state and territory
// governments had published by the end of 2026, covering the rules that
// change after the dataset ends.
func TestLaterYears(t *testing.T) {
	tests := []struct {
		region string
		day    string
		name   string // "" = not a holiday
	}{
		// Anzac Day on a Saturday (2026) and a Sunday (2027).
		{"AU-NSW", "2026-04-27", "Anzac Day (additional day)"},
		{"AU-NSW", "2027-04-26", "Anzac Day (additional day)"},
		{"AU-ACT", "2026-04-27", "Anzac Day (additional day)"},
		{"AU-ACT", "2027-04-26", "Anzac Day (additional day)"},
		{"AU-WA", "2026-04-27", "Anzac Day (additional day)"},
		{"AU-QLD", "2026-04-27", ""},
		{"AU-QLD", "2027-04-26", "Anzac Day (additional day)"},
		{"AU-SA", "2027-04-26", ""},
		{"AU-VIC", "2026-04-27", ""},
		{"AU-TAS", "2027-04-26", ""},

		{"AU-VIC", "2026-03-09", "Labour Day"},
		{"AU-VIC", "2026-06-08", "King's Birthday"},
		{"AU-VIC", "2026-09-25", "Friday before the AFL Grand Final"},
		{"AU-VIC", "2026-11-03", "Melbourne Cup"},
		{"AU-VIC", "2026-12-28", "Boxing Day (additional day)"},
		{"AU-NSW", "2027-06-14", "King's Birthday"},
		{"AU-NSW", "2026-10-05", "Labour Day"},
		{"AU-ACT", "2026-06-01", "Reconciliation Day"},
		{"AU-ACT", "2027-05-31", "Reconciliation Day"},
		{"AU-ACT", "2028-05-29", "Reconciliation Day"},
		{"AU-QLD", "2026-05-04", "Labour Day"},
		{"AU-QLD", "2027-10-04", "King's Birthday"},
		{"AU-QLD", "2028-01-03", "New Year's Day (additional day)"},
		{"AU-SA", "2026-03-09", "Adelaide Cup Day"},
		{"AU-SA", "2026-12-28", "Proclamation Day (additional day)"},
		{"AU-SA", "2027-12-27", "Christmas Day (additional day)"},
		{"AU-SA", "2027-12-28", "Proclamation Day (additional day)"},
		{"AU-TAS", "2026-03-09", "Eight Hours Day"},
		{"AU-TAS", "2026-04-05", ""},
		{"AU-TAS", "2027-03-28", "Easter Sunday"},

		// Western Australia before and after its 2028 changes.
		{"AU-WA", "2026-03-02", "Labour Day"},
		{"AU-WA", "2026-06-01", "Western Australia Day"},
		{"AU-WA", "2026-09-28", "King's Birthday"},
		{"AU-WA", "2027-09-27", "King's Birthday"},
		{"AU-WA", "2027-03-27", ""},
		{"AU-WA", "2028-03-13", "Labour Day"},
		{"AU-WA", "2029-03-19", "Labour Day"},
		{"AU-WA", "2028-04-15", "Easter Saturday"},
		{"AU-WA", "2028-06-12", "King's Birthday"},
		{"AU-WA", "2028-09-25", "Show Day"},
		{"AU-WA", "2029-09-24", "Show Day"},
		{"AU-WA", "2028-11-13", "Western Australia Day"},
		{"AU-WA", "2029-11-12", "Western Australia Day"},
		{"AU-WA", "2028-06-05", ""},
	}
	for _, tt := range tests {
		d, err := time.Parse("2006-01-02", tt.day)
		if err != nil {
			t.Fatal(err)
		}
		got := ByMonth(tt.region, d.Year())[int(d.Month())][d.Day()]
		if got != tt.name {
			t.Errorf("%s %s = %q, want %q", tt.region, tt.day, got, tt.name)
		}
	}
}

func TestRegions(t *testing.T) {
	if len(Regions()) != 8 {
		t.Errorf("Regions() = %d regions, want 8", len(Regions()))
	}
	if !ValidRegion("AU-VIC") {
		t.Error("AU-VIC should be valid")
	}
	for _, code := range []string{"", "VIC", "au-vic", "NZ"} {
		if ValidRegion(code) {
			t.Errorf("%q should not be valid", code)
		}
		if got := ForYear(code, 2026); got != nil {
			t.Errorf("ForYear(%q) = %v, want nil", code, got)
		}
	}
}

// Easter Monday and Anzac Day coincided in 2011: both names are kept.
func TestSameDayHolidaysMerge(t *testing.T) {
	got := ByMonth("AU-VIC", 2011)[4][25]
	if got != "Easter Monday / Anzac Day" {
		t.Errorf("25 April 2011 = %q", got)
	}
}

func weekday(day string) string {
	d, _ := time.Parse("2006-01-02", day)
	return d.Weekday().String()[:3]
}

func sortedKeys(m map[string]string) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
