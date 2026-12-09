package server

import (
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"log/slog"
	"net/http"
	"slices"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/baely/officetracker/internal/auth"
	"github.com/baely/officetracker/internal/config"
	"github.com/baely/officetracker/internal/database"
	"github.com/baely/officetracker/internal/embed"
	v1 "github.com/baely/officetracker/internal/implementation/v1"
	"github.com/baely/officetracker/internal/report"
	"github.com/baely/officetracker/internal/util"
	"github.com/baely/officetracker/pkg/model"
)

type Server struct {
	http.Server
	cfg   config.AppConfigurer
	db    database.Databaser
	redis *database.Redis
	auth  *auth.Auth

	// v1 implementation
	v1 *v1.Service
}

func NewServer(cfg config.AppConfigurer, db database.Databaser, redis *database.Redis, reporter report.Reporter) (*Server, error) {
	s := &Server{
		db:    db,
		redis: redis,
		cfg:   cfg,
		v1:    v1.New(db, reporter),
	}

	author, err := auth.NewAuth(cfg, db, redis)
	if err != nil {
		return nil, fmt.Errorf("failed to initialize auth: %w", err)
	}
	s.auth = author

	limiter := newRateLimiter(redis, authedRateLimits, unauthedRateLimits)
	r := chi.NewMux().With(injectAuth(db, cfg), s.logRequest, limiter.middleware)

	// Suspension page (must be accessible to suspended users)
	r.Get("/suspended", s.handleSuspended)

	// Form routes
	r.Get("/", s.handleIndex)
	r.Get("/{year:[0-9]{4}}-{month:[0-9]{1,2}}", s.handleForm)

	// API routes
	r.Route("/api/v1", func(r chi.Router) {
		// Handlers needing the auth service live here rather than apiRouter.
		r.With(AllowedAuthMethods(auth.MethodSSO, auth.MethodSecret)).
			Get("/account/link", s.handleAccountLinkURL)
		r.With(AllowedAuthMethods(auth.MethodSSO, auth.MethodSecret, auth.MethodExcluded)).
			Post("/auth/logout", s.handleLogoutToken)
		apiRouter(s.v1)(r)
	})

	r.Route("/mcp/v1", func(r chi.Router) {
		mcpRouter(s.v1)(r)
	})

	// Settings available in both standalone and integrated modes
	r.Get("/settings", s.handleSettings)

	// Yearly report and export page
	r.Get("/report", s.handleReport)

	// Help page: how the app works. Public.
	r.Get("/help", s.handleHelp)

	// Feedback form. Signed-out visitors get contact details instead.
	r.Get("/feedback", s.handleFeedback)

	// Public stats dashboard (unauthenticated, aggregate-only).
	r.Get("/stats", s.handleStats)

	// Integrated app routes
	switch integratedCfg := cfg.(type) {
	case config.IntegratedApp:
		// Auth routes
		r.Route("/auth", auth.Router(integratedCfg, s.db, s.auth))
		r.Get("/login", s.handleLogin)
		r.Get("/logout", s.handleLogout)
		// Cool stuff
		r.Get("/developer", s.handleDeveloper)
		// Boring stuff
		r.Get("/tos", s.handleTos)
		r.Get("/privacy", s.handlePrivacy)
	}

	r.Route("/static", staticHandler)
	r.Get("/favicon.ico", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/png")
		w.Header().Set("Cache-Control", "public, max-age=604800, immutable")
		w.Write(embed.OfficeBuilding)
	})

	r.NotFound(s.handleNotFound)

	port := cfg.GetApp().Port
	if port == "" {
		port = "8080"
	}
	s.Server = http.Server{
		Addr:    fmt.Sprintf(":%s", port),
		Handler: r,
	}

	return s, nil
}

func (s *Server) Run() error {
	slog.Info(fmt.Sprintf("Server listening on %s", s.Addr))
	if err := s.Server.ListenAndServe(); err != nil {
		return err
	}
	return nil
}

// handleIndex handles the index route:
// - if the app is standalone or integrated and the user is logged in, it redirects to the form
// - if the app is integrated and the user is not logged in, it shows the hero
func (s *Server) handleIndex(w http.ResponseWriter, r *http.Request) {
	switch s.cfg.(type) {
	case config.StandaloneApp:
		http.Redirect(w, r, fmt.Sprintf("/%s", time.Now().Format("2006-01")), http.StatusTemporaryRedirect)
		return
	case config.IntegratedApp:
		method, _ := getAuthMethod(r)
		var loggedInMethods = []auth.Method{auth.MethodSSO, auth.MethodSecret}
		if slices.Contains(loggedInMethods, method) {
			if userID, err := getUserID(r); err == nil && userID != 0 {
				http.Redirect(w, r, fmt.Sprintf("/%s", time.Now().Format("2006-01")), http.StatusTemporaryRedirect)
				return
			}
		}

		s.handleHero(w, r)
	default:
		s.handleHero(w, r)
	}
}

func (s *Server) handleForm(w http.ResponseWriter, r *http.Request) {
	userID, err := getUserID(r)
	if errors.Is(err, ErrNoUserInCtx) || userID == 0 {
		slog.Info("no user id in context, redirecting to login")
		http.Redirect(w, r, "/", http.StatusTemporaryRedirect)
		return
	}
	if err != nil {
		err = fmt.Errorf("failed to get user id: %w", err)
		errorPage(w, r, err, internalErrorMsg, http.StatusInternalServerError)
		return
	}

	yearStr := chi.URLParam(r, "year")
	monthStr := chi.URLParam(r, "month")
	if yearStr == "" || monthStr == "" {
		http.Redirect(w, r, fmt.Sprintf("/%s", time.Now().Format("2006-01")), http.StatusTemporaryRedirect)
		return
	}
	year, err := strconv.Atoi(yearStr)
	if err != nil {
		err = fmt.Errorf("failed to convert year to int: %w", err)
		errorPage(w, r, err, "Invalid date", http.StatusBadRequest)
		return
	}
	month, err := strconv.Atoi(monthStr)
	if err != nil {
		err = fmt.Errorf("failed to convert month to int: %w", err)
		errorPage(w, r, err, "Invalid date", http.StatusBadRequest)
		return
	}

	calendarPrefs, err := s.db.GetCalendarPreferences(userID)
	if err != nil {
		err = fmt.Errorf("failed to get calendar preferences: %w", err)
		errorPage(w, r, err, internalErrorMsg, http.StatusInternalServerError)
		return
	}
	startMonth := util.NormaliseStartMonth(calendarPrefs.TrackingYearStartMonth)

	// Translate the displayed calendar month/year into its tracking-year label.
	year = util.TrackingYear(month, year, startMonth)

	yearlyData, err := s.v1.GetYear(model.GetYearRequest{
		Meta: model.GetYearRequestMeta{
			UserID: userID,
			Year:   year,
		},
	})
	if err != nil {
		err = fmt.Errorf("failed to get year data: %w", err)
		errorPage(w, r, err, internalErrorMsg, http.StatusInternalServerError)
		return
	}
	yearlyNotes, err := s.v1.GetNotes(model.GetNotesRequest{
		Meta: model.GetNotesRequestMeta{
			UserID: userID,
			Year:   year,
		},
	})
	if err != nil {
		err = fmt.Errorf("failed to get year note: %w", err)
		errorPage(w, r, err, internalErrorMsg, http.StatusInternalServerError)
		return
	}

	yearlyDataByte, err := json.Marshal(yearlyData)
	if err != nil {
		err = fmt.Errorf("failed to marshal yearly data: %w", err)
		errorPage(w, r, err, internalErrorMsg, http.StatusInternalServerError)
		return
	}
	yearlyNotesByte, err := json.Marshal(yearlyNotes)
	if err != nil {
		err = fmt.Errorf("failed to marshal yearly notes: %w", err)
		errorPage(w, r, err, internalErrorMsg, http.StatusInternalServerError)
		return
	}
	yearlyDataStr := string(yearlyDataByte)
	yearlyNotesStr := string(yearlyNotesByte)

	targetPrefs, err := s.db.GetTargetPreferences(userID)
	if err != nil {
		err = fmt.Errorf("failed to get target preferences: %w", err)
		errorPage(w, r, err, internalErrorMsg, http.StatusInternalServerError)
		return
	}

	serveForm(w, r, formPage{
		YearlyState:        template.JS(yearlyDataStr),
		YearlyNotes:        template.JS(yearlyNotesStr),
		TrackingStartMonth: startMonth,
		TargetPercent:      targetPrefs.TargetPercent,
		TargetCadence:      util.NormaliseTargetCadence(targetPrefs.TargetCadence),
	})
}

// handleReport serves the yearly report page: the per-month attendance summary
// for a tracking year plus the CSV/PDF export actions.
func (s *Server) handleReport(w http.ResponseWriter, r *http.Request) {
	userID, err := getUserID(r)
	if errors.Is(err, ErrNoUserInCtx) || userID == 0 {
		slog.Info("no user id in context, redirecting to login")
		http.Redirect(w, r, "/", http.StatusTemporaryRedirect)
		return
	}
	if err != nil {
		err = fmt.Errorf("failed to get user id: %w", err)
		errorPage(w, r, err, internalErrorMsg, http.StatusInternalServerError)
		return
	}

	calendarPrefs, err := s.db.GetCalendarPreferences(userID)
	if err != nil {
		err = fmt.Errorf("failed to get calendar preferences: %w", err)
		errorPage(w, r, err, internalErrorMsg, http.StatusInternalServerError)
		return
	}
	startMonth := util.NormaliseStartMonth(calendarPrefs.TrackingYearStartMonth)

	// Default to the tracking year containing today, overridable via ?year=.
	now := time.Now()
	year := util.TrackingYear(int(now.Month()), now.Year(), startMonth)
	if q := r.URL.Query().Get("year"); q != "" {
		if y, err := strconv.Atoi(q); err == nil {
			year = y
		}
	}

	yearlyData, err := s.v1.GetYear(model.GetYearRequest{
		Meta: model.GetYearRequestMeta{
			UserID: userID,
			Year:   year,
		},
	})
	if err != nil {
		err = fmt.Errorf("failed to get year data: %w", err)
		errorPage(w, r, err, internalErrorMsg, http.StatusInternalServerError)
		return
	}

	targetPrefs, err := s.db.GetTargetPreferences(userID)
	if err != nil {
		err = fmt.Errorf("failed to get target preferences: %w", err)
		errorPage(w, r, err, internalErrorMsg, http.StatusInternalServerError)
		return
	}

	rows, headline := buildReportSummary(yearlyData.Data, year, startMonth)
	var weeklyHeadline string
	if targetPrefs.TargetPercent > 0 && targetPrefs.TargetCadence == model.TargetCadenceWeekly {
		onTarget, weeks := buildWeeklySummary(yearlyData.Data, year, startMonth, targetPrefs.TargetPercent, now)
		if weeks == 1 {
			verb := "missed"
			if onTarget == 1 {
				verb = "met"
			}
			weeklyHeadline = fmt.Sprintf("The one finished week so far %s the %d%% weekly target.", verb, targetPrefs.TargetPercent)
		} else if weeks > 1 {
			weeklyHeadline = fmt.Sprintf("Met the %d%% weekly target in %d of %d finished weeks.", targetPrefs.TargetPercent, onTarget, weeks)
		}
	}
	serveReport(w, r, reportPage{
		Year:           year,
		Rows:           rows,
		Headline:       headline,
		WeeklyHeadline: weeklyHeadline,
	})
}

func (s *Server) handleHero(w http.ResponseWriter, r *http.Request) {
	serveHero(w, r, heroPage{})
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	ssoUri, err := s.auth.Auth0SSOUri()

	if err != nil {
		slog.Error(fmt.Sprintf("failed to generate SSO URI: %v", err))
		errorPage(w, r, err, internalErrorMsg, http.StatusInternalServerError)
		return
	}
	http.Redirect(w, r, ssoUri, http.StatusTemporaryRedirect)
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	cfg := s.cfg.(config.IntegratedApp)
	auth.ClearCookie(cfg, w)
	http.Redirect(w, r, "/", http.StatusTemporaryRedirect)
}

func (s *Server) handleSettings(w http.ResponseWriter, r *http.Request) {
	userID, err := getUserID(r)
	if errors.Is(err, ErrNoUserInCtx) || userID == 0 {
		slog.Info("no user id in context, redirecting to login")
		http.Redirect(w, r, "/", http.StatusTemporaryRedirect)
		return
	}
	if err != nil {
		err = fmt.Errorf("failed to get user id: %w", err)
		errorPage(w, r, err, internalErrorMsg, http.StatusInternalServerError)
		return
	}
	settings, err := s.v1.GetSettings(model.GetSettingsRequest{
		Meta: model.GetSettingsRequestMeta{
			UserID: userID,
		},
	})
	if err != nil {
		err = fmt.Errorf("failed to get settings: %w", err)
		errorPage(w, r, err, internalErrorMsg, http.StatusInternalServerError)
		return
	}

	// Handle Auth0 auth only for integrated mode
	var authURL string
	var linkedAccounts []model.LinkedAccount
	switch s.cfg.(type) {
	case config.IntegratedApp:
		authURL, err = s.auth.GenerateAuth0AuthLink(userID)
		if err != nil {
			errorPage(w, r, fmt.Errorf("failed to generate auth0 auth link: %v", err), internalErrorMsg, http.StatusInternalServerError)
			return
		}
		linkedAccounts = settings.LinkedAccounts
	default:
		// Standalone mode - no Auth0 integration
		authURL = ""
		linkedAccounts = []model.LinkedAccount{}
	}

	serveSettings(w, r, settingsPage{
		LinkedAccounts:      linkedAccounts,
		Auth0AuthURL:        authURL,
		ThemePreferences:    settings.ThemePreferences,
		SchedulePreferences: settings.SchedulePreferences,
		CalendarPreferences: settings.CalendarPreferences,
		TargetPreferences:   settings.TargetPreferences,
	})
}

// handleAccountLinkURL returns an Auth0 account-linking URL for the signed-in
// user (expires after 10 minutes).
func (s *Server) handleAccountLinkURL(w http.ResponseWriter, r *http.Request) {
	if s.auth == nil {
		writeError(w, "account linking is not available", http.StatusNotImplemented)
		return
	}
	userID, err := getUserID(r)
	if err != nil || userID == 0 {
		writeError(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	url, err := s.auth.GenerateAuth0AuthLink(userID)
	if err != nil {
		slog.Error(fmt.Sprintf("failed to generate account link url: %v", err))
		writeError(w, internalErrorMsg, http.StatusInternalServerError)
		return
	}
	b, err := json.Marshal(map[string]string{"url": url})
	if err != nil {
		writeError(w, internalErrorMsg, http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Write(b)
}

// handleLogoutToken revokes the API token presented on this request. No-op for
// standalone and cookie/SSO sessions.
func (s *Server) handleLogoutToken(w http.ResponseWriter, r *http.Request) {
	cfg, ok := s.cfg.(config.IntegratedApp)
	if !ok {
		w.WriteHeader(http.StatusOK)
		return
	}
	secret, method := auth.GetAuth(cfg, r)
	if method == auth.MethodSecret && secret != "" {
		if err := s.db.RevokeSecretByValue(secret); err != nil {
			slog.Error(fmt.Sprintf("failed to revoke token on logout: %v", err))
			writeError(w, internalErrorMsg, http.StatusInternalServerError)
			return
		}
		slog.Info("revoked token on logout")
	}
	w.WriteHeader(http.StatusOK)
}

func (s *Server) handleDeveloper(w http.ResponseWriter, r *http.Request) {
	// API token management now lives on the settings page.
	http.Redirect(w, r, "/settings#api-tokens", http.StatusTemporaryRedirect)
}

func (s *Server) handleTos(w http.ResponseWriter, r *http.Request) {
	serveTos(w, r, tosPage{})
}

func (s *Server) handlePrivacy(w http.ResponseWriter, r *http.Request) {
	servePrivacy(w, r, privacyPage{})
}

func (s *Server) handleHelp(w http.ResponseWriter, r *http.Request) {
	serveHelp(w, r, helpPage{})
}

func (s *Server) handleFeedback(w http.ResponseWriter, r *http.Request) {
	serveFeedback(w, r, feedbackPage{})
}

func (s *Server) handleSuspended(w http.ResponseWriter, r *http.Request) {
	serveSuspended(w, r, suspendedPage{})
}

func (s *Server) handleStats(w http.ResponseWriter, r *http.Request) {
	resp, err := s.v1.GetStats(model.GetStatsRequest{})
	if err != nil {
		errorPage(w, r, err, internalErrorMsg, http.StatusInternalServerError)
		return
	}
	serveStats(w, r, statsPage{
		Groups:      groupStatWidgets(resp.Widgets),
		LastUpdated: formatLastUpdated(resp.ComputedAt),
	})
}

func (s *Server) handleNotFound(w http.ResponseWriter, r *http.Request) {
	errorPage(w, r, nil, "Not found", http.StatusNotFound)
}

func staticHandler(r chi.Router) {
	r.Get("/github-mark-white.png", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/png")
		w.Header().Set("Cache-Control", "public, max-age=604800, immutable")
		w.Write(embed.GitHubMark)
	})
	r.Get("/office-building.png", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/png")
		w.Header().Set("Cache-Control", "public, max-age=604800, immutable")
		w.Write(embed.OfficeBuilding)
	})
	r.Get("/app.css", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/css")
		w.Header().Set("Cache-Control", "public, max-age=604800, immutable")
		w.Write(embed.AppCSS)
	})
	r.Get("/themes.css", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/css")
		w.Header().Set("Cache-Control", "public, max-age=604800, immutable")
		w.Write(embed.ThemesCSS)
	})
	r.Get("/skyline.svg", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/svg+xml")
		w.Header().Set("Cache-Control", "public, max-age=604800, immutable")
		w.Write(embed.SkylineSVG)
	})
	r.Get("/hundred.svg", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/svg+xml")
		w.Header().Set("Cache-Control", "public, max-age=604800, immutable")
		w.Write(embed.HundredSVG)
	})
}
