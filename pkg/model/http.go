package model

type Response struct {
	ContentType string
	Data        interface{}
}

type GetYearRequest struct {
	Meta GetYearRequestMeta `meta:"meta" json:"-" schema:"-"`
}

type GetYearRequestMeta struct {
	UserID int `meta:"user_id"`
	Year   int `meta:"year"`
}

type GetYearResponse struct {
	Data YearState `json:"data"`
}

type GetMonthRequest struct {
	Meta GetMonthRequestMeta `meta:"meta" json:"-" schema:"-"`
}

type GetMonthRequestMeta struct {
	UserID int `meta:"user_id"`
	Year   int `meta:"year"`
	Month  int `meta:"month"`
}

type GetMonthResponse struct {
	Data MonthState `json:"data"`
}

type PutMonthRequest struct {
	Meta PutMonthRequestMeta `meta:"meta" json:"-" schema:"-"`
	Data MonthState          `json:"data"`
}

type PutMonthRequestMeta struct {
	UserID int `meta:"user_id"`
	Year   int `meta:"year"`
	Month  int `meta:"month"`
}

type PutMonthResponse struct {
}

type GetDayRequest struct {
	Meta GetDayRequestMeta `meta:"meta" json:"-" schema:"-"`
}

type GetDayRequestMeta struct {
	UserID int `meta:"user_id"`
	Year   int `meta:"year"`
	Month  int `meta:"month"`
	Day    int `meta:"day"`
}

type GetDayResponse struct {
	Data DayState `json:"data"`
}

type PutDayRequest struct {
	Meta PutDayRequestMeta `meta:"meta" schema:"-"`
	Data DayState          `json:"data"`
}

type PutDayRequestMeta struct {
	UserID int `meta:"user_id"`
	Year   int `meta:"year"`
	Month  int `meta:"month"`
	Day    int `meta:"day"`
}

type PutDayResponse struct {
}

type McpGetMonthRequest struct {
	Year  int
	Month int
}

type McpGetMonthResponse struct {
	Dates []struct {
		Date  int
		State string
	}
}

type McpPutDayRequest struct {
	Year  int
	Month int
	Date  int
	State string
}

type McpPutDayResponse struct{}

type GetNoteRequest struct {
	Meta GetNoteRequestMeta `meta:"meta" json:"-" schema:"-"`
}

type GetNoteRequestMeta struct {
	UserID int `meta:"user_id"`
	Year   int `meta:"year"`
	Month  int `meta:"month"`
}

type GetNoteResponse struct {
	Data Note `json:"data"`
}

type PutNoteRequest struct {
	Meta PutNoteRequestMeta `meta:"meta" json:"-" schema:"-"`
	Data Note               `json:"data"`
}

type PutNoteRequestMeta struct {
	UserID int `meta:"user_id"`
	Year   int `meta:"year"`
	Month  int `meta:"month"`
}

type PutNoteResponse struct {
}

type GetNotesRequest struct {
	Meta GetNotesRequestMeta `meta:"meta" json:"-" schema:"-"`
}

type GetNotesRequestMeta struct {
	UserID int `meta:"user_id"`
	Year   int `meta:"year"`
}

type GetNotesResponse struct {
	Data map[int]Note `json:"data"`
}

type GetSettingsRequest struct {
	Meta GetSettingsRequestMeta `meta:"meta" json:"-" schema:"-"`
}

type GetSettingsRequestMeta struct {
	UserID int `meta:"user_id"`
}

type ThemePreferences struct {
	Theme            string `json:"theme"`
	WeatherEnabled   bool   `json:"weather_enabled"`
	TimeBasedEnabled bool   `json:"time_based_enabled"`
	Location         string `json:"location,omitempty"`
}

type SchedulePreferences struct {
	Monday    State `json:"monday"`
	Tuesday   State `json:"tuesday"`
	Wednesday State `json:"wednesday"`
	Thursday  State `json:"thursday"`
	Friday    State `json:"friday"`
	Saturday  State `json:"saturday"`
	Sunday    State `json:"sunday"`
}

// CalendarPreferences holds settings that control how the reporting/tracking year
// is laid out for a user.
type CalendarPreferences struct {
	// TrackingYearStartMonth is the month (1-12) the tracking year starts on.
	TrackingYearStartMonth int `json:"tracking_year_start_month"`
}

// Cadences an attendance target can be measured over.
const (
	TargetCadenceMonthly = "monthly"
	TargetCadenceWeekly  = "weekly" // Monday-Sunday
)

// TargetPreferences holds the user's attendance target.
// Targets are optional: a zero TargetPercent means no target is set.
type TargetPreferences struct {
	// TargetPercent is the attendance target (1-100) applied to each period.
	// 0 = no target.
	TargetPercent int `json:"target_percent"`
	// TargetCadence is the period the target applies to: "monthly" or
	// "weekly". Updates that omit it leave the stored cadence unchanged, so
	// clients that predate weekly targets keep working.
	TargetCadence string `json:"target_cadence,omitempty"`
}

// HolidayPreferences controls which public holidays are prefilled on the
// user's calendar.
type HolidayPreferences struct {
	// Region is the ISO 3166-2 code of the state or territory whose public
	// holidays to prefill, e.g. "AU-VIC". Empty = no prefill.
	Region string `json:"region"`
}

// HolidayRegion is a region that HolidayPreferences.Region can be set to.
type HolidayRegion struct {
	Code string `json:"code"`
	Name string `json:"name"`
}

type LinkedAccount struct {
	Provider        string `json:"provider"`
	ProviderDisplay string `json:"provider_display"`
	Nickname        string `json:"nickname"`
}

type GetSettingsResponse struct {
	LinkedAccounts      []LinkedAccount     `json:"linked_accounts"`
	ThemePreferences    ThemePreferences    `json:"theme_preferences"`
	SchedulePreferences SchedulePreferences `json:"schedule_preferences"`
	CalendarPreferences CalendarPreferences `json:"calendar_preferences"`
	TargetPreferences   TargetPreferences   `json:"target_preferences"`
	HolidayPreferences  HolidayPreferences  `json:"holiday_preferences"`
	// HolidayRegions lists the regions HolidayPreferences.Region accepts.
	HolidayRegions []HolidayRegion `json:"holiday_regions"`
}

type UpdateThemePreferencesRequest struct {
	Meta UpdateThemePreferencesRequestMeta `meta:"meta" json:"-" schema:"-"`
	Data ThemePreferences                  `json:"data"`
}

type UpdateThemePreferencesRequestMeta struct {
	UserID int `meta:"user_id"`
}

type UpdateThemePreferencesResponse struct{}

type UpdateSchedulePreferencesRequest struct {
	Meta UpdateSchedulePreferencesRequestMeta `meta:"meta" json:"-" schema:"-"`
	Data SchedulePreferences                  `json:"data"`
}

type UpdateSchedulePreferencesRequestMeta struct {
	UserID int `meta:"user_id"`
}

type UpdateSchedulePreferencesResponse struct{}

type UpdateCalendarPreferencesRequest struct {
	Meta UpdateCalendarPreferencesRequestMeta `meta:"meta" json:"-" schema:"-"`
	Data CalendarPreferences                  `json:"data"`
}

type UpdateCalendarPreferencesRequestMeta struct {
	UserID int `meta:"user_id"`
}

type UpdateCalendarPreferencesResponse struct{}

type UpdateTargetPreferencesRequest struct {
	Meta UpdateTargetPreferencesRequestMeta `meta:"meta" json:"-" schema:"-"`
	Data TargetPreferences                  `json:"data"`
}

type UpdateTargetPreferencesRequestMeta struct {
	UserID int `meta:"user_id"`
}

type UpdateTargetPreferencesResponse struct{}

type UpdateHolidayPreferencesRequest struct {
	Meta UpdateHolidayPreferencesRequestMeta `meta:"meta" json:"-" schema:"-"`
	Data HolidayPreferences                  `json:"data"`
}

type UpdateHolidayPreferencesRequestMeta struct {
	UserID int `meta:"user_id"`
}

type UpdateHolidayPreferencesResponse struct{}

// Kinds of message the feedback form accepts.
const (
	FeedbackKindFeedback = "feedback"
	FeedbackKindBug      = "bug"
)

// Feedback is a message a user sends to the people running Officetracker.
type Feedback struct {
	Kind    string `json:"kind"`
	Message string `json:"message"`
	// Page is the path the user was on when they opened the form, if known.
	Page string `json:"page,omitempty"`
	// Contact is an optional address to reply to.
	Contact string `json:"contact,omitempty"`
}

type PostFeedbackRequest struct {
	Meta PostFeedbackRequestMeta `meta:"meta" json:"-" schema:"-"`
	Data Feedback                `json:"data"`
}

type PostFeedbackRequestMeta struct {
	UserID int `meta:"user_id"`
}

type PostFeedbackResponse struct{}

// BadRequestError is returned by service methods when the request is invalid
// in a way the client can fix. Its message is safe to show to the user and the
// API responds with 400 instead of 500.
type BadRequestError struct {
	Message string
}

func (e *BadRequestError) Error() string { return e.Message }

// Token management models
type PostSecretRequest struct {
	Meta PostSecretRequestMeta `meta:"meta" json:"-" schema:"-"`
	Data PostSecretRequestData `json:"data"`
}

type PostSecretRequestMeta struct {
	UserID int `meta:"user_id"`
}

type PostSecretRequestData struct {
	Name string `json:"name"`
}

type PostSecretResponse struct {
	Secret string `json:"secret"`
}

type ListTokensRequest struct {
	Meta ListTokensRequestMeta `meta:"meta" json:"-" schema:"-"`
}

type ListTokensRequestMeta struct {
	UserID int `meta:"user_id"`
}

type TokenInfo struct {
	TokenID   int    `json:"token_id"`
	Name      string `json:"name"`
	CreatedAt string `json:"created_at"`
}

type ListTokensResponse struct {
	Tokens []TokenInfo `json:"tokens"`
}

type RevokeTokenRequest struct {
	Meta RevokeTokenRequestMeta `meta:"meta" json:"-" schema:"-"`
}

type RevokeTokenRequestMeta struct {
	UserID  int `meta:"user_id"`
	TokenID int `meta:"token_id"`
}

type RevokeTokenResponse struct {
	Success bool `json:"success"`
}

type GetReportRequest struct {
	Meta GetReportRequestMeta `meta:"meta" json:"-" schema:"-"`
	Name string               `schema:"name"`
}

type GetReportRequestMeta struct {
	UserID int `meta:"user_id"`
	Year   int `meta:"year"`
}

type GetReportCSVRequest struct {
	Meta GetReportCSVRequestMeta `meta:"meta" json:"-" schema:"-"`
}

type GetReportCSVRequestMeta struct {
	UserID int `meta:"user_id"`
	Year   int `meta:"year"`
}

type HealthCheckRequest struct {
}

type HealthCheckResponse struct {
	Status string `json:"status"`
}

type ValidateAuthRequest struct {
	Meta ValidateAuthRequestMeta `meta:"meta" json:"-" schema:"-"`
}

type ValidateAuthRequestMeta struct {
	UserID int `meta:"user_id"`
}

type ValidateAuthResponse struct {
	Status string `json:"status"`
}

type Error struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}
