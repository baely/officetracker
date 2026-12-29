package model

type State int

const (
	StateUntracked = State(iota)
	StateWorkFromHome
	StateWorkFromOffice
	StateOther
	// Scheduled/planned states (lighter versions)
	StateScheduledWorkFromHome
	StateScheduledWorkFromOffice
	StateScheduledOther
)

type DayState struct {
	State State `json:"state"`
	// Holiday is the name of the public holiday on this day in the user's
	// holiday region, if any. It is only set when reading a year of state and
	// is ignored when saving.
	Holiday string `json:"holiday,omitempty"`
}

type MonthState struct {
	Days map[int]DayState `json:"days"`
}

type YearState struct {
	Months map[int]MonthState `json:"months"`
}

type Note struct {
	Note string `json:"note"`
}

// DefaultTrackingYearStartMonth is the month (1-12) a tracking year starts on by
// default. October matches the original hardcoded behaviour.
const DefaultTrackingYearStartMonth = 10
