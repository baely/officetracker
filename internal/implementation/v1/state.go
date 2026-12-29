package v1

import (
	"fmt"
	"time"

	"github.com/baely/officetracker/internal/holidays"
	"github.com/baely/officetracker/internal/util"
	"github.com/baely/officetracker/pkg/model"
)

// trackingStartMonth returns the user's configured tracking-year start month (1-12),
// falling back to the default when unset.
func (i *Service) trackingStartMonth(userID int) (int, error) {
	prefs, err := i.db.GetCalendarPreferences(userID)
	if err != nil {
		return 0, fmt.Errorf("failed to get calendar preferences: %w", err)
	}
	return util.NormaliseStartMonth(prefs.TrackingYearStartMonth), nil
}

func (i *Service) GetDay(req model.GetDayRequest) (model.GetDayResponse, error) {
	state, err := i.db.GetDay(req.Meta.UserID, req.Meta.Day, req.Meta.Month, req.Meta.Year)
	if err != nil {
		err = fmt.Errorf("failed to get day: %w", err)
		return model.GetDayResponse{}, err
	}

	return model.GetDayResponse{
		Data: state,
	}, nil
}

func (i *Service) PutDay(req model.PutDayRequest) (model.PutDayResponse, error) {
	err := i.db.SaveDay(req.Meta.UserID, req.Meta.Day, req.Meta.Month, req.Meta.Year, req.Data)
	if err != nil {
		err = fmt.Errorf("failed to save day: %w", err)
		return model.PutDayResponse{}, err
	}

	return model.PutDayResponse{}, nil
}

func (i *Service) GetMonth(req model.GetMonthRequest) (model.GetMonthResponse, error) {
	state, err := i.db.GetMonth(req.Meta.UserID, req.Meta.Month, req.Meta.Year)
	if err != nil {
		err = fmt.Errorf("failed to get month: %w", err)
		return model.GetMonthResponse{}, err
	}

	return model.GetMonthResponse{
		Data: state,
	}, nil
}

func (i *Service) PutMonth(req model.PutMonthRequest) (model.PutMonthResponse, error) {
	err := i.db.SaveMonth(req.Meta.UserID, req.Meta.Month, req.Meta.Year, req.Data)
	if err != nil {
		err = fmt.Errorf("failed to save month: %w", err)
		return model.PutMonthResponse{}, err
	}

	return model.PutMonthResponse{}, nil
}

func (i *Service) GetYear(req model.GetYearRequest) (model.GetYearResponse, error) {
	startMonth, err := i.trackingStartMonth(req.Meta.UserID)
	if err != nil {
		return model.GetYearResponse{}, err
	}

	state, err := i.db.GetYear(req.Meta.UserID, req.Meta.Year, startMonth)
	if err != nil {
		err = fmt.Errorf("failed to get year: %w", err)
		return model.GetYearResponse{}, err
	}

	// Get schedule preferences to merge with actual state
	schedulePrefs, err := i.db.GetSchedulePreferences(req.Meta.UserID)
	if err != nil {
		err = fmt.Errorf("failed to get schedule preferences: %w", err)
		return model.GetYearResponse{}, err
	}

	// Merge schedule preferences with actual state
	mergedState := i.mergeScheduleWithYear(state, schedulePrefs, req.Meta.Year, startMonth)

	// Public holidays take the place of the weekly schedule on their day
	holidayPrefs, err := i.db.GetHolidayPreferences(req.Meta.UserID)
	if err != nil {
		err = fmt.Errorf("failed to get holiday preferences: %w", err)
		return model.GetYearResponse{}, err
	}
	if holidays.ValidRegion(holidayPrefs.Region) {
		from, to := trackingYearBounds(req.Meta.Year, startMonth)
		list, err := i.db.GetPublicHolidays(holidayPrefs.Region, from, to)
		if err != nil {
			err = fmt.Errorf("failed to get public holidays: %w", err)
			return model.GetYearResponse{}, err
		}
		mergedState = mergeHolidaysWithYear(mergedState, list)
	}

	return model.GetYearResponse{
		Data: mergedState,
	}, nil
}

func (i *Service) GetNote(req model.GetNoteRequest) (model.GetNoteResponse, error) {
	note, err := i.db.GetNote(req.Meta.UserID, req.Meta.Month, req.Meta.Year)
	if err != nil {
		err = fmt.Errorf("failed to get note: %w", err)
		return model.GetNoteResponse{}, err
	}

	return model.GetNoteResponse{
		Data: note,
	}, nil
}

func (i *Service) PutNote(req model.PutNoteRequest) (model.PutNoteResponse, error) {
	err := i.db.SaveNote(req.Meta.UserID, req.Meta.Month, req.Meta.Year, req.Data.Note)
	if err != nil {
		err = fmt.Errorf("failed to save note: %w", err)
		return model.PutNoteResponse{}, err
	}

	return model.PutNoteResponse{}, nil
}

func (i *Service) GetNotes(req model.GetNotesRequest) (model.GetNotesResponse, error) {
	startMonth, err := i.trackingStartMonth(req.Meta.UserID)
	if err != nil {
		return model.GetNotesResponse{}, err
	}

	notes, err := i.db.GetNotes(req.Meta.UserID, req.Meta.Year, startMonth)
	if err != nil {
		err = fmt.Errorf("failed to get notes: %w", err)
		return model.GetNotesResponse{}, err
	}

	return model.GetNotesResponse{
		Data: notes,
	}, nil
}

// mergeScheduleWithYear merges schedule preferences with actual state data for a year
func (i *Service) mergeScheduleWithYear(yearState model.YearState, schedulePrefs model.SchedulePreferences, year int, startMonth int) model.YearState {
	startMonth = util.NormaliseStartMonth(startMonth)
	firstYear, secondYear := util.TrackingYearCalendarYears(year, startMonth)

	// Create a map for day of week to schedule state
	dayOfWeekToState := map[time.Weekday]model.State{
		time.Sunday:    schedulePrefs.Sunday,
		time.Monday:    schedulePrefs.Monday,
		time.Tuesday:   schedulePrefs.Tuesday,
		time.Wednesday: schedulePrefs.Wednesday,
		time.Thursday:  schedulePrefs.Thursday,
		time.Friday:    schedulePrefs.Friday,
		time.Saturday:  schedulePrefs.Saturday,
	}

	// Process each month
	for month := 1; month <= 12; month++ {
		// Determine which calendar year this month belongs to within the tracking year
		var monthYear int
		if month >= startMonth {
			monthYear = firstYear
		} else {
			monthYear = secondYear
		}

		// Initialize month if it doesn't exist
		if yearState.Months == nil {
			yearState.Months = make(map[int]model.MonthState)
		}
		if _, exists := yearState.Months[month]; !exists {
			yearState.Months[month] = model.MonthState{
				Days: make(map[int]model.DayState),
			}
		}

		// Get days in this month
		daysInMonth := time.Date(monthYear, time.Month(month+1), 0, 0, 0, 0, 0, time.UTC).Day()

		// Process each day in the month
		for day := 1; day <= daysInMonth; day++ {
			date := time.Date(monthYear, time.Month(month), day, 0, 0, 0, 0, time.UTC)
			dayOfWeek := date.Weekday()
			
			// Check if this day has actual state data
			monthState := yearState.Months[month]
			dayState, hasActualState := monthState.Days[day]
			
			// Show scheduled state if:
			// 1. No actual state is set, OR
			// 2. Actual state is explicitly set to untracked (0)
			shouldShowScheduled := !hasActualState || (hasActualState && dayState.State == model.StateUntracked)
			
			if shouldShowScheduled {
				// Check if there's a schedule for this day
				if scheduledState := dayOfWeekToState[dayOfWeek]; scheduledState != model.StateUntracked {
					// Convert regular state to scheduled state
					var actualScheduledState model.State
					switch scheduledState {
					case model.StateWorkFromHome:
						actualScheduledState = model.StateScheduledWorkFromHome
					case model.StateWorkFromOffice:
						actualScheduledState = model.StateScheduledWorkFromOffice
					case model.StateOther:
						actualScheduledState = model.StateScheduledOther
					default:
						continue // Skip untracked
					}
					// Add/update with scheduled state
					monthState.Days[day] = model.DayState{State: actualScheduledState}
					yearState.Months[month] = monthState
				}
			}
		}
	}

	return yearState
}

// trackingYearBounds returns the first and last day of a tracking year.
func trackingYearBounds(year int, startMonth int) (time.Time, time.Time) {
	startMonth = util.NormaliseStartMonth(startMonth)
	firstYear, _ := util.TrackingYearCalendarYears(year, startMonth)
	from := time.Date(firstYear, time.Month(startMonth), 1, 0, 0, 0, 0, time.UTC)
	return from, from.AddDate(1, 0, -1)
}

// mergeHolidaysWithYear marks public holidays on a tracking year of state.
// The holidays must all fall inside that tracking year. Every holiday is
// labelled with its name. A holiday the user has not recorded anything on
// shows as scheduled "other", so it is left out of attendance totals,
// replacing whatever the weekly schedule put there.
func mergeHolidaysWithYear(yearState model.YearState, list []holidays.Holiday) model.YearState {
	if len(list) == 0 {
		return yearState
	}
	if yearState.Months == nil {
		yearState.Months = make(map[int]model.MonthState)
	}
	for _, h := range list {
		month := int(h.Date.Month())
		monthState := yearState.Months[month]
		if monthState.Days == nil {
			monthState.Days = make(map[int]model.DayState)
		}
		dayState := monthState.Days[h.Date.Day()]
		dayState.Holiday = h.Name
		switch dayState.State {
		case model.StateUntracked, model.StateScheduledWorkFromHome, model.StateScheduledWorkFromOffice:
			dayState.State = model.StateScheduledOther
		}
		monthState.Days[h.Date.Day()] = dayState
		yearState.Months[month] = monthState
	}

	return yearState
}
