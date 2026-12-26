package httpapi

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"mime"
	"net"
	"net/http"
	"net/mail"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"
)

type Config struct {
	DB                     *sql.DB
	Environment            string
	AdminToken             string
	IntakeProxyToken       string
	TOTPEncryptionKey      []byte
	AnalyticsURL           string
	InternalAnalyticsToken string
}

type server struct {
	config      Config
	rateMu      sync.Mutex
	rateBuckets map[string]requestRateBucket
	httpClient  *http.Client
}

type requestRateBucket struct {
	start time.Time
	count int
}

type healthResponse struct {
	Status  string `json:"status"`
	Service string `json:"service"`
}

type appointmentRequestInput struct {
	FirstName        string `json:"firstName"`
	LastName         string `json:"lastName"`
	PhoneCountryISO2 string `json:"phoneCountryIso2"`
	PhoneCountryCode string `json:"phoneCountryCode"`
	PhoneNumber      string `json:"phoneNumber"`
	PhoneE164        string `json:"phoneE164"`
	Email            string `json:"email"`
	WhoNeedsCare     string `json:"whoNeedsCare"`
	PrimaryService   string `json:"primaryService"`
	PreferredDate    string `json:"preferredDate"`
	PreferredTime    string `json:"preferredTime"`
	AdditionalNotes  string `json:"additionalNotes"`
}

type appointmentRequest struct {
	ID               int64     `json:"id"`
	FirstName        string    `json:"firstName"`
	LastName         string    `json:"lastName"`
	PhoneCountryISO2 string    `json:"phoneCountryIso2"`
	PhoneCountryCode string    `json:"phoneCountryCode"`
	PhoneNumber      string    `json:"phoneNumber"`
	PhoneE164        string    `json:"phoneE164"`
	Email            string    `json:"email"`
	WhoNeedsCare     string    `json:"whoNeedsCare"`
	PrimaryService   string    `json:"primaryService"`
	PreferredDate    *string   `json:"preferredDate,omitempty"`
	PreferredTime    *string   `json:"preferredTime,omitempty"`
	AdditionalNotes  string    `json:"additionalNotes"`
	Status           string    `json:"status"`
	AssignedToUserID *int64    `json:"assignedToUserId,omitempty"`
	AssignedToName   string    `json:"assignedToName,omitempty"`
	CreatedAt        time.Time `json:"createdAt"`
	UpdatedAt        time.Time `json:"updatedAt"`
}

type callRequest struct {
	ID        int64     `json:"id"`
	FirstName string    `json:"firstName"`
	LastName  string    `json:"lastName"`
	Phone     string    `json:"phone"`
	Email     string    `json:"email"`
	CareType  string    `json:"careType"`
	Message   string    `json:"message"`
	Status    string    `json:"status"`
	CreatedAt time.Time `json:"createdAt"`
}

type adminOverview struct {
	Requests                []callRequest        `json:"requests"`
	AppointmentRequests     []appointmentRequest `json:"appointmentRequests"`
	AppointmentRequestTotal int                  `json:"appointmentRequestTotal"`
	AppointmentCounts       map[string]int       `json:"appointmentCounts"`
	ActiveStaffCount        int                  `json:"activeStaffCount"`
	RequestPage             int                  `json:"requestPage"`
	RequestPageSize         int                  `json:"requestPageSize"`
	RequestTotal            int                  `json:"requestTotal"`
	RequestCounts           map[string]int       `json:"requestCounts"`
	Activity                []adminActivity      `json:"activity"`
	Services                []serviceState       `json:"services"`
	Traffic                 trafficSummary       `json:"traffic"`
}

type adminReport struct {
	From                string               `json:"from"`
	To                  string               `json:"to"`
	GeneratedAt         time.Time            `json:"generatedAt"`
	TotalRequests       int                  `json:"totalRequests"`
	RequestCounts       map[string]int       `json:"requestCounts"`
	TotalAppointments   int                  `json:"totalAppointments"`
	AppointmentCounts   map[string]int       `json:"appointmentCounts"`
	AppointmentRequests []appointmentRequest `json:"appointmentRequests"`
	TotalPageViews      int64                `json:"totalPageViews"`
	TopPages            []pageView           `json:"topPages"`
	Requests            []callRequest        `json:"requests"`
	Activity            []adminActivity      `json:"activity"`
}

type adminActivity struct {
	ID                   int64     `json:"id"`
	Action               string    `json:"action"`
	RequestID            *int64    `json:"requestId,omitempty"`
	AppointmentRequestID *int64    `json:"appointmentRequestId,omitempty"`
	ActorUserID          *int64    `json:"actorUserId,omitempty"`
	Details              string    `json:"details,omitempty"`
	CreatedAt            time.Time `json:"createdAt"`
}

type serviceState struct {
	Name   string `json:"name"`
	Status string `json:"status"`
}

type trafficSummary struct {
	PeriodDays int        `json:"periodDays"`
	Status     string     `json:"status"`
	TotalViews int64      `json:"totalViews"`
	TopPages   []pageView `json:"topPages"`
}

type pageView struct {
	PagePath string `json:"pagePath"`
	Views    int64  `json:"views"`
}

func New() http.Handler {
	return NewWithConfig(Config{})
}

func NewWithConfig(config Config) http.Handler {
	s := &server{
		config:     config,
		httpClient: &http.Client{Timeout: 3 * time.Second},
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", health)
	mux.HandleFunc("POST /auth/login", s.authLogin)
	mux.HandleFunc("POST /auth/verify", s.authVerify)
	mux.HandleFunc("GET /auth/session", s.authSession)
	mux.HandleFunc("POST /auth/logout", s.authLogout)
	mux.HandleFunc("PATCH /auth/profile", s.authUpdateProfile)
	mux.HandleFunc("GET /auth/users", s.adminUsers(s.authListUsers))
	mux.HandleFunc("POST /auth/users", s.adminUsers(s.authCreateUser))
	mux.HandleFunc("PATCH /auth/users/{id}", s.adminUsers(s.authUpdateUser))
	mux.HandleFunc("POST /auth/users/{id}/reset-password", s.adminUsers(s.authResetPassword))
	mux.HandleFunc("POST /auth/users/{id}/invitation", s.adminUsers(s.authIssueInvitation))
	mux.HandleFunc("POST /auth/invitations/accept", s.acceptUserInvitation)
	mux.HandleFunc("POST /appointments", s.submitAppointmentRequest)
	mux.HandleFunc("POST /analytics/pageview", s.recordPageView)
	mux.HandleFunc("GET /admin/overview", s.admin(s.adminOverview))
	mux.HandleFunc("POST /admin/page-view", s.admin(s.adminOnly(s.recordAdminPageView)))
	mux.HandleFunc("GET /admin/activity", s.admin(s.adminOnly(s.adminActivity)))
	mux.HandleFunc("GET /admin/report", s.admin(s.adminOnly(s.adminReport)))
	mux.HandleFunc("PATCH /admin/call-requests/{id}/status", s.admin(s.adminOnly(s.updateCallRequestStatus)))
	mux.HandleFunc("PATCH /admin/appointment-requests/{id}/assignment", s.admin(s.adminOnly(s.assignAppointmentRequest)))
	mux.HandleFunc("PATCH /admin/appointment-requests/{id}/status", s.admin(s.updateAppointmentRequestStatus))
	return securityHeaders(mux)
}

func health(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, healthResponse{Status: "ok", Service: "go-api"})
}

func (s *server) submitAppointmentRequest(w http.ResponseWriter, r *http.Request) {
	if !s.authorizeAppointmentProxy(w, r) {
		return
	}
	if !s.allowAppointmentRequest(r) {
		http.Error(w, "too many requests; please call us instead", http.StatusTooManyRequests)
		return
	}

	var input appointmentRequestInput
	if err := decodeJSON(w, r, &input, 16*1024); err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}
	input.FirstName = strings.TrimSpace(input.FirstName)
	input.LastName = strings.TrimSpace(input.LastName)
	input.PhoneCountryISO2 = strings.ToUpper(strings.TrimSpace(input.PhoneCountryISO2))
	input.PhoneCountryCode = strings.TrimSpace(input.PhoneCountryCode)
	input.PhoneNumber = strings.TrimSpace(input.PhoneNumber)
	input.PhoneE164 = strings.TrimSpace(input.PhoneE164)
	input.Email = strings.TrimSpace(input.Email)
	input.WhoNeedsCare = strings.TrimSpace(input.WhoNeedsCare)
	input.PrimaryService = strings.TrimSpace(input.PrimaryService)
	input.PreferredDate = strings.TrimSpace(input.PreferredDate)
	input.PreferredTime = strings.TrimSpace(input.PreferredTime)
	input.AdditionalNotes = strings.TrimSpace(input.AdditionalNotes)

	if input.FirstName == "" || input.LastName == "" ||
		!validText(input.FirstName, 100) || !validPersonName(input.FirstName) ||
		!validText(input.LastName, 100) || !validPersonName(input.LastName) ||
		!validPhoneCountryISO2(input.PhoneCountryISO2) ||
		!validPhoneCountryCode(input.PhoneCountryCode) ||
		!validPhone(input.PhoneNumber) || len(input.PhoneNumber) > 30 ||
		!validPhoneE164(input.PhoneE164) ||
		!strings.HasPrefix(input.PhoneE164, input.PhoneCountryCode) ||
		!validEmail(input.Email) || !validWhoNeedsCare(input.WhoNeedsCare) ||
		!validCareType(input.PrimaryService) || !validAppointmentTime(input.PreferredTime) ||
		!validText(input.AdditionalNotes, 500) {
		http.Error(w, "please check the provided details", http.StatusBadRequest)
		return
	}
	var preferredDate any
	if input.PreferredDate != "" {
		parsedDate, err := time.Parse("2006-01-02", input.PreferredDate)
		if err != nil {
			http.Error(w, "please check the provided details", http.StatusBadRequest)
			return
		}
		preferredDate = parsedDate
	}
	var preferredTime any
	if input.PreferredTime != "" {
		preferredTime = input.PreferredTime
	}
	if s.config.DB == nil {
		http.Error(w, "appointment requests are unavailable", http.StatusServiceUnavailable)
		return
	}

	var id int64
	var status string
	var submittedAt time.Time
	err := s.config.DB.QueryRowContext(r.Context(), `
		INSERT INTO public.appointment_requests (
			first_name, last_name, phone_country_iso2, phone_country_code,
			phone_number, phone_e164, email, who_needs_care, primary_service,
			preferred_date, preferred_time, additional_notes
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, NULLIF($12, ''))
		RETURNING id, status, created_at
	`, input.FirstName, input.LastName, input.PhoneCountryISO2, input.PhoneCountryCode,
		input.PhoneNumber, input.PhoneE164, input.Email, input.WhoNeedsCare, input.PrimaryService,
		preferredDate, preferredTime, input.AdditionalNotes,
	).Scan(&id, &status, &submittedAt)
	if err != nil {
		http.Error(w, "could not save your appointment request; please call us", http.StatusServiceUnavailable)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"id": id, "status": status, "submittedAt": submittedAt,
	})
}

func (s *server) recordPageView(w http.ResponseWriter, r *http.Request) {
	if !s.developmentOnly(w) {
		return
	}
	if !s.devTokenConfigured() {
		http.Error(w, "local admin access is not configured", http.StatusServiceUnavailable)
		return
	}
	if s.config.DB == nil {
		http.Error(w, "analytics is unavailable", http.StatusServiceUnavailable)
		return
	}
	var event struct {
		PagePath string `json:"pagePath"`
	}
	if err := decodeJSON(w, r, &event, 1024); err != nil || !validPagePath(event.PagePath) {
		http.Error(w, "invalid page view", http.StatusBadRequest)
		return
	}
	_, err := s.config.DB.ExecContext(r.Context(), `
		INSERT INTO page_views_daily (view_date, page_path, view_count)
		VALUES (CURRENT_DATE, $1, 1)
		ON CONFLICT (view_date, page_path)
		DO UPDATE SET view_count = page_views_daily.view_count + 1
	`, event.PagePath)
	if err != nil {
		http.Error(w, "analytics is unavailable", http.StatusServiceUnavailable)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *server) recordAdminPageView(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Page string `json:"page"`
	}
	if err := decodeJSON(w, r, &input, 1024); err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}
	if !validAdminPage(input.Page) {
		http.Error(w, "invalid admin page", http.StatusBadRequest)
		return
	}
	if _, err := s.config.DB.ExecContext(r.Context(), `
		INSERT INTO admin_activity (action, details, actor_user_id)
		VALUES ('admin_page_view', $1, $2)
	`, "page="+input.Page, adminActorID(r)); err != nil {
		http.Error(w, "could not record admin page visit", http.StatusServiceUnavailable)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func validAdminPage(page string) bool {
	switch page {
	case "overview", "bookings", "staff", "reports":
		return true
	default:
		return false
	}
}

func (s *server) admin(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if s.config.Environment == "production" {
			if !s.requireSession(w, r, r.Method != http.MethodGet && r.Method != http.MethodHead) {
				return
			}
			if s.config.DB == nil {
				http.Error(w, "admin data is unavailable", http.StatusServiceUnavailable)
				return
			}
			next(w, r)
			return
		}
		if r.Header.Get("Authorization") != "" {
			if !s.developmentOnly(w) {
				return
			}
			if !s.devTokenConfigured() {
				http.Error(w, "local admin access is not configured", http.StatusServiceUnavailable)
				return
			}
			if !s.authorized(r) {
				w.Header().Set("WWW-Authenticate", "Bearer")
				http.Error(w, "unauthorized", http.StatusUnauthorized)
				return
			}
			if s.config.DB == nil {
				http.Error(w, "admin data is unavailable", http.StatusServiceUnavailable)
				return
			}
			next(w, r)
			return
		}
		if cookie, err := r.Cookie(sessionCookieName); err == nil && cookie.Value != "" {
			if !s.requireSession(w, r, r.Method != http.MethodGet && r.Method != http.MethodHead) {
				return
			}
			if s.config.DB == nil {
				http.Error(w, "admin data is unavailable", http.StatusServiceUnavailable)
				return
			}
			next(w, r)
			return
		}
		if !s.developmentOnly(w) {
			return
		}
		if !s.devTokenConfigured() {
			http.Error(w, "local admin access is not configured", http.StatusServiceUnavailable)
			return
		}
		if !s.authorized(r) {
			w.Header().Set("WWW-Authenticate", "Bearer")
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		if s.config.DB == nil {
			http.Error(w, "admin data is unavailable", http.StatusServiceUnavailable)
			return
		}
		next(w, r)
	}
}

func (s *server) adminOnly(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if identity, ok := r.Context().Value(sessionIdentityKey{}).(authIdentity); ok {
			if !isAdminRole(identity.Role) {
				http.Error(w, "forbidden: administrator role required", http.StatusForbidden)
				return
			}
		} else if s.config.Environment == "production" {
			http.Error(w, "forbidden: administrator role required", http.StatusForbidden)
			return
		}
		next(w, r)
	}
}

func (s *server) adminOverview(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	identity, hasIdentity := r.Context().Value(sessionIdentityKey{}).(authIdentity)
	staffView := hasIdentity && identity.Role == "staff"
	search := strings.TrimSpace(r.URL.Query().Get("search"))
	status := r.URL.Query().Get("status")
	page := 1
	if pageValue := r.URL.Query().Get("page"); pageValue != "" {
		parsedPage, err := strconv.Atoi(pageValue)
		if err != nil || parsedPage < 1 || parsedPage > 1_000_000 {
			http.Error(w, "invalid request page", http.StatusBadRequest)
			return
		}
		page = parsedPage
	}
	if !validText(search, 100) || (status != "" && !validRequestStatus(status)) {
		http.Error(w, "invalid request filters", http.StatusBadRequest)
		return
	}
	if r.URL.Query().Get("monitoring") != "1" {
		if _, err := s.config.DB.ExecContext(ctx, `
			INSERT INTO admin_activity (action, actor_user_id) VALUES ('view_dashboard', $1)
		`, adminActorID(r)); err != nil {
			http.Error(w, "could not record admin activity", http.StatusServiceUnavailable)
			return
		}
	}

	result := adminOverview{
		Requests:            []callRequest{},
		AppointmentRequests: []appointmentRequest{},
		AppointmentCounts: map[string]int{
			"Pending": 0, "Under Review": 0, "Assigned": 0, "Accepted": 0,
			"Confirmed": 0, "Rescheduled": 0, "Completed": 0, "Cancelled": 0, "Declined": 0,
		},
		RequestPage:     page,
		RequestPageSize: 100,
		RequestCounts: map[string]int{
			"new":       0,
			"contacted": 0,
			"closed":    0,
		},
		Services: []serviceState{
			{Name: "Go API", Status: "healthy"},
			{Name: "PostgreSQL", Status: "healthy"},
		},
		Activity: []adminActivity{},
		Traffic:  trafficSummary{PeriodDays: 30, Status: "unavailable", TopPages: []pageView{}},
	}
	err := s.config.DB.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM call_requests
		WHERE NOT $3
		  AND ($1 = '' OR strpos(lower(concat_ws(' ', first_name, last_name, phone, email, care_type, message)), lower($1)) > 0)
		  AND ($2 = '' OR status = $2)
	`, search, status, staffView).Scan(&result.RequestTotal)
	if err != nil {
		http.Error(w, "could not count matching call requests", http.StatusServiceUnavailable)
		return
	}
	pageCount := (result.RequestTotal + result.RequestPageSize - 1) / result.RequestPageSize
	if pageCount == 0 {
		page = 1
	} else if page > pageCount {
		page = pageCount
	}
	result.RequestPage = page

	rows, err := s.config.DB.QueryContext(ctx, `
		SELECT id, first_name, last_name, phone, email, care_type, message, status, created_at
		FROM call_requests
		WHERE NOT $4
		  AND ($1 = '' OR strpos(lower(concat_ws(' ', first_name, last_name, phone, email, care_type, message)), lower($1)) > 0)
		  AND ($2 = '' OR status = $2)
		ORDER BY created_at DESC
		LIMIT 100
		OFFSET $3
	`, search, status, (page-1)*result.RequestPageSize, staffView)
	if err != nil {
		http.Error(w, "could not load call requests", http.StatusServiceUnavailable)
		return
	}
	for rows.Next() {
		var request callRequest
		if err := rows.Scan(
			&request.ID, &request.FirstName, &request.LastName, &request.Phone,
			&request.Email, &request.CareType, &request.Message, &request.Status,
			&request.CreatedAt,
		); err != nil {
			rows.Close()
			http.Error(w, "could not load call requests", http.StatusServiceUnavailable)
			return
		}
		result.Requests = append(result.Requests, request)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		http.Error(w, "could not load call requests", http.StatusServiceUnavailable)
		return
	}
	rows.Close()

	if !staffView {
		countRows, err := s.config.DB.QueryContext(ctx, `
			SELECT status, COUNT(*) FROM call_requests GROUP BY status
		`)
		if err != nil {
			http.Error(w, "could not load request counts", http.StatusServiceUnavailable)
			return
		}
		for countRows.Next() {
			var status string
			var count int
			if err := countRows.Scan(&status, &count); err != nil {
				countRows.Close()
				http.Error(w, "could not load request counts", http.StatusServiceUnavailable)
				return
			}
			result.RequestCounts[status] = count
		}
		if err := countRows.Err(); err != nil {
			countRows.Close()
			http.Error(w, "could not load request counts", http.StatusServiceUnavailable)
			return
		}
		countRows.Close()
	}

	if err := s.config.DB.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM public.appointment_requests
		WHERE (NOT $1 OR assigned_to_user_id = $2)
	`, staffView, identity.ID).Scan(&result.AppointmentRequestTotal); err != nil {
		http.Error(w, "could not count appointment requests", http.StatusServiceUnavailable)
		return
	}
	if !staffView {
		if err := s.config.DB.QueryRowContext(ctx, `
			SELECT COUNT(*) FROM auth_users
			WHERE role = 'staff' AND active = TRUE AND availability = 'active'
		`).Scan(&result.ActiveStaffCount); err != nil {
			http.Error(w, "could not count active staff", http.StatusServiceUnavailable)
			return
		}
	}
	appointmentCounts, err := s.config.DB.QueryContext(ctx, `
		SELECT status, COUNT(*) FROM public.appointment_requests
		WHERE (NOT $1 OR assigned_to_user_id = $2)
		GROUP BY status
	`, staffView, identity.ID)
	if err != nil {
		http.Error(w, "could not load appointment counts", http.StatusServiceUnavailable)
		return
	}
	for appointmentCounts.Next() {
		var status string
		var count int
		if err := appointmentCounts.Scan(&status, &count); err != nil {
			appointmentCounts.Close()
			http.Error(w, "could not load appointment counts", http.StatusServiceUnavailable)
			return
		}
		result.AppointmentCounts[status] = count
	}
	if err := appointmentCounts.Err(); err != nil {
		appointmentCounts.Close()
		http.Error(w, "could not load appointment counts", http.StatusServiceUnavailable)
		return
	}
	appointmentCounts.Close()
	appointmentRows, err := s.config.DB.QueryContext(ctx, `
		SELECT ar.id, ar.first_name, ar.last_name, ar.phone_country_iso2, ar.phone_country_code,
			ar.phone_number, ar.phone_e164, ar.email, ar.who_needs_care, ar.primary_service,
			ar.preferred_date, ar.preferred_time, COALESCE(ar.additional_notes, ''),
			ar.status, ar.assigned_to_user_id,
			COALESCE(NULLIF(concat_ws(' ', u.first_name, u.last_name), ''), u.email, ''),
			ar.created_at, ar.updated_at
		FROM public.appointment_requests ar
		LEFT JOIN auth_users u ON u.id = ar.assigned_to_user_id
		WHERE (NOT $1 OR ar.assigned_to_user_id = $2)
		ORDER BY ar.created_at DESC
		LIMIT 100
	`, staffView, identity.ID)
	if err != nil {
		http.Error(w, "could not load appointment requests", http.StatusServiceUnavailable)
		return
	}
	for appointmentRows.Next() {
		var request appointmentRequest
		var preferredDate sql.NullTime
		var preferredTime sql.NullString
		var assignedToUserID sql.NullInt64
		if err := appointmentRows.Scan(
			&request.ID, &request.FirstName, &request.LastName,
			&request.PhoneCountryISO2, &request.PhoneCountryCode,
			&request.PhoneNumber, &request.PhoneE164, &request.Email,
			&request.WhoNeedsCare, &request.PrimaryService,
			&preferredDate, &preferredTime, &request.AdditionalNotes,
			&request.Status, &assignedToUserID, &request.AssignedToName,
			&request.CreatedAt, &request.UpdatedAt,
		); err != nil {
			appointmentRows.Close()
			http.Error(w, "could not load appointment requests", http.StatusServiceUnavailable)
			return
		}
		if preferredDate.Valid {
			date := preferredDate.Time.Format("2006-01-02")
			request.PreferredDate = &date
		}
		if preferredTime.Valid {
			request.PreferredTime = &preferredTime.String
		}
		if assignedToUserID.Valid {
			request.AssignedToUserID = &assignedToUserID.Int64
		}
		result.AppointmentRequests = append(result.AppointmentRequests, request)
	}
	if err := appointmentRows.Err(); err != nil {
		appointmentRows.Close()
		http.Error(w, "could not load appointment requests", http.StatusServiceUnavailable)
		return
	}
	appointmentRows.Close()

	activityRows, err := s.config.DB.QueryContext(ctx, `
		SELECT id, action, request_id, appointment_request_id, details, created_at, actor_user_id
		FROM admin_activity
		WHERE (NOT $1 OR actor_user_id = $2 OR appointment_request_id IN (
			SELECT id FROM public.appointment_requests WHERE assigned_to_user_id = $2
		))
		ORDER BY created_at DESC
		LIMIT 20
	`, staffView, identity.ID)
	if err != nil {
		http.Error(w, "could not load admin activity", http.StatusServiceUnavailable)
		return
	}
	for activityRows.Next() {
		var activity adminActivity
		var requestID, appointmentRequestID, actorID sql.NullInt64
		if err := activityRows.Scan(
			&activity.ID, &activity.Action, &requestID, &appointmentRequestID,
			&activity.Details, &activity.CreatedAt, &actorID,
		); err != nil {
			activityRows.Close()
			http.Error(w, "could not load admin activity", http.StatusServiceUnavailable)
			return
		}
		if requestID.Valid {
			activity.RequestID = &requestID.Int64
		}
		if appointmentRequestID.Valid {
			activity.AppointmentRequestID = &appointmentRequestID.Int64
		}
		if actorID.Valid {
			activity.ActorUserID = &actorID.Int64
		}
		result.Activity = append(result.Activity, activity)
	}
	if err := activityRows.Err(); err != nil {
		activityRows.Close()
		http.Error(w, "could not load admin activity", http.StatusServiceUnavailable)
		return
	}
	activityRows.Close()

	s.readPythonHealth(ctx, &result.Services)
	s.readTrafficSummary(ctx, &result)
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, result)
}

func (s *server) adminActivity(w http.ResponseWriter, r *http.Request) {
	from, to, err := parseReportRange(r.URL.Query().Get("from"), r.URL.Query().Get("to"))
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	rows, err := s.config.DB.QueryContext(r.Context(), `
		SELECT id, action, details, created_at, actor_user_id
		FROM admin_activity
		WHERE created_at >= $1 AND created_at < $2
		ORDER BY created_at DESC
	`, from, to.AddDate(0, 0, 1))
	if err != nil {
		http.Error(w, "could not load admin activity", http.StatusServiceUnavailable)
		return
	}
	defer rows.Close()

	activity := []adminActivity{}
	for rows.Next() {
		var item adminActivity
		var actorID sql.NullInt64
		if err := rows.Scan(&item.ID, &item.Action, &item.Details, &item.CreatedAt, &actorID); err != nil {
			http.Error(w, "could not load admin activity", http.StatusServiceUnavailable)
			return
		}
		if actorID.Valid {
			item.ActorUserID = &actorID.Int64
		}
		activity = append(activity, item)
	}
	if err := rows.Err(); err != nil {
		http.Error(w, "could not load admin activity", http.StatusServiceUnavailable)
		return
	}

	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, map[string][]adminActivity{"activity": activity})
}

func (s *server) adminReport(w http.ResponseWriter, r *http.Request) {
	from, to, err := parseReportRange(r.URL.Query().Get("from"), r.URL.Query().Get("to"))
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	ctx := r.Context()
	if r.URL.Query().Get("monitoring") != "1" {
		if _, err := s.config.DB.ExecContext(ctx, `
			INSERT INTO admin_activity (action, details, actor_user_id)
			VALUES ('report_generated', $1, $2)
		`, from.Format("2006-01-02")+" to "+to.Format("2006-01-02"), adminActorID(r)); err != nil {
			http.Error(w, "could not record report activity", http.StatusServiceUnavailable)
			return
		}
	}

	report := adminReport{
		From:          from.Format("2006-01-02"),
		To:            to.Format("2006-01-02"),
		GeneratedAt:   time.Now().UTC(),
		RequestCounts: map[string]int{"new": 0, "contacted": 0, "closed": 0},
		AppointmentCounts: map[string]int{
			"Confirmed": 0, "Rescheduled": 0, "Completed": 0,
		},
		AppointmentRequests: []appointmentRequest{},
		TopPages:            []pageView{},
		Requests:            []callRequest{},
		Activity:            []adminActivity{},
	}
	requestRows, err := s.config.DB.QueryContext(ctx, `
		SELECT id, first_name, last_name, phone, email, care_type, message, status, created_at
		FROM call_requests
		WHERE created_at >= $1 AND created_at < $2
		ORDER BY created_at DESC
	`, from, to.AddDate(0, 0, 1))
	if err != nil {
		http.Error(w, "could not load report requests", http.StatusServiceUnavailable)
		return
	}
	for requestRows.Next() {
		var request callRequest
		if err := requestRows.Scan(
			&request.ID, &request.FirstName, &request.LastName, &request.Phone,
			&request.Email, &request.CareType, &request.Message, &request.Status,
			&request.CreatedAt,
		); err != nil {
			requestRows.Close()
			http.Error(w, "could not load report requests", http.StatusServiceUnavailable)
			return
		}
		report.Requests = append(report.Requests, request)
		report.TotalRequests++
		report.RequestCounts[request.Status]++
	}
	if err := requestRows.Err(); err != nil {
		requestRows.Close()
		http.Error(w, "could not load report requests", http.StatusServiceUnavailable)
		return
	}
	requestRows.Close()

	appointmentRows, err := s.config.DB.QueryContext(ctx, `
		SELECT ar.id, ar.first_name, ar.last_name, ar.phone_country_iso2, ar.phone_country_code,
			ar.phone_number, ar.phone_e164, ar.email, ar.who_needs_care, ar.primary_service,
			ar.preferred_date, ar.preferred_time, COALESCE(ar.additional_notes, ''),
			ar.status, ar.assigned_to_user_id,
			COALESCE(NULLIF(concat_ws(' ', u.first_name, u.last_name), ''), u.email, ''),
			ar.created_at, ar.updated_at
		FROM public.appointment_requests ar
		LEFT JOIN auth_users u ON u.id = ar.assigned_to_user_id
		WHERE ar.preferred_date >= $1 AND ar.preferred_date <= $2
		  AND ar.status IN ('Confirmed', 'Rescheduled', 'Completed')
		ORDER BY ar.preferred_date ASC, ar.preferred_time ASC, ar.created_at DESC
	`, from, to)
	if err != nil {
		http.Error(w, "could not load report appointments", http.StatusServiceUnavailable)
		return
	}
	for appointmentRows.Next() {
		var booking appointmentRequest
		var preferredDate sql.NullTime
		var preferredTime sql.NullString
		var assignedToUserID sql.NullInt64
		if err := appointmentRows.Scan(
			&booking.ID, &booking.FirstName, &booking.LastName,
			&booking.PhoneCountryISO2, &booking.PhoneCountryCode,
			&booking.PhoneNumber, &booking.PhoneE164, &booking.Email,
			&booking.WhoNeedsCare, &booking.PrimaryService,
			&preferredDate, &preferredTime, &booking.AdditionalNotes,
			&booking.Status, &assignedToUserID, &booking.AssignedToName,
			&booking.CreatedAt, &booking.UpdatedAt,
		); err != nil {
			appointmentRows.Close()
			http.Error(w, "could not load report appointments", http.StatusServiceUnavailable)
			return
		}
		if preferredDate.Valid {
			date := preferredDate.Time.Format("2006-01-02")
			booking.PreferredDate = &date
		}
		if preferredTime.Valid {
			booking.PreferredTime = &preferredTime.String
		}
		if assignedToUserID.Valid {
			booking.AssignedToUserID = &assignedToUserID.Int64
		}
		report.AppointmentRequests = append(report.AppointmentRequests, booking)
		report.AppointmentCounts[booking.Status]++
		report.TotalAppointments++
	}
	if err := appointmentRows.Err(); err != nil {
		appointmentRows.Close()
		http.Error(w, "could not load report appointments", http.StatusServiceUnavailable)
		return
	}
	appointmentRows.Close()

	activityRows, err := s.config.DB.QueryContext(ctx, `
		SELECT id, action, request_id, details, created_at, actor_user_id
		FROM admin_activity
		WHERE created_at >= $1 AND created_at < $2
		ORDER BY created_at DESC
	`, from, to.AddDate(0, 0, 1))
	if err != nil {
		http.Error(w, "could not load report activity", http.StatusServiceUnavailable)
		return
	}
	for activityRows.Next() {
		var activity adminActivity
		if err := activityRows.Scan(
			&activity.ID, &activity.Action, &activity.RequestID, &activity.Details, &activity.CreatedAt,
			&activity.ActorUserID,
		); err != nil {
			activityRows.Close()
			http.Error(w, "could not load report activity", http.StatusServiceUnavailable)
			return
		}
		report.Activity = append(report.Activity, activity)
	}
	if err := activityRows.Err(); err != nil {
		activityRows.Close()
		http.Error(w, "could not load report activity", http.StatusServiceUnavailable)
		return
	}
	activityRows.Close()

	pageRows, err := s.config.DB.QueryContext(ctx, `
		SELECT page_path, SUM(view_count)::bigint AS views,
		       SUM(SUM(view_count)) OVER ()::bigint AS total_views
		FROM page_views_daily
		WHERE view_date >= $1 AND view_date <= $2
		GROUP BY page_path
		ORDER BY views DESC, page_path ASC
		LIMIT 10
	`, from, to)
	if err != nil {
		http.Error(w, "could not load report traffic", http.StatusServiceUnavailable)
		return
	}
	for pageRows.Next() {
		var page pageView
		if err := pageRows.Scan(&page.PagePath, &page.Views, &report.TotalPageViews); err != nil {
			pageRows.Close()
			http.Error(w, "could not load report traffic", http.StatusServiceUnavailable)
			return
		}
		report.TopPages = append(report.TopPages, page)
	}
	if err := pageRows.Err(); err != nil {
		pageRows.Close()
		http.Error(w, "could not load report traffic", http.StatusServiceUnavailable)
		return
	}
	pageRows.Close()

	writeJSON(w, http.StatusOK, report)
}

func (s *server) updateCallRequestStatus(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		http.Error(w, "invalid request id", http.StatusBadRequest)
		return
	}
	var input struct {
		Status string `json:"status"`
	}
	if err := decodeJSON(w, r, &input, 1024); err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}
	if !validRequestStatus(input.Status) {
		http.Error(w, "invalid request status", http.StatusBadRequest)
		return
	}
	tx, err := s.config.DB.BeginTx(r.Context(), nil)
	if err != nil {
		http.Error(w, "could not update request", http.StatusServiceUnavailable)
		return
	}
	defer tx.Rollback()
	result, err := tx.ExecContext(r.Context(), `
		UPDATE call_requests SET status = $1 WHERE id = $2
	`, input.Status, id)
	if err != nil {
		http.Error(w, "could not update request", http.StatusServiceUnavailable)
		return
	}
	affected, err := result.RowsAffected()
	if err != nil {
		http.Error(w, "could not update request", http.StatusServiceUnavailable)
		return
	}
	if affected == 0 {
		http.Error(w, "call request not found", http.StatusNotFound)
		return
	}
	if _, err := tx.ExecContext(r.Context(), `
		INSERT INTO admin_activity (action, request_id, details, actor_user_id)
		VALUES ('request_status_changed', $1, $2, $3)
	`, id, input.Status, adminActorID(r)); err != nil {
		http.Error(w, "could not record admin activity", http.StatusServiceUnavailable)
		return
	}
	if err := tx.Commit(); err != nil {
		http.Error(w, "could not update request", http.StatusServiceUnavailable)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *server) updateAppointmentRequestStatus(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		http.Error(w, "invalid appointment request id", http.StatusBadRequest)
		return
	}
	var input struct {
		Status string `json:"status"`
	}
	if err := decodeJSON(w, r, &input, 1024); err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}
	if !validAppointmentRequestStatus(input.Status) {
		http.Error(w, "invalid appointment request status", http.StatusBadRequest)
		return
	}
	identity, hasIdentity := r.Context().Value(sessionIdentityKey{}).(authIdentity)
	staffView := hasIdentity && identity.Role == "staff"
	tx, err := s.config.DB.BeginTx(r.Context(), nil)
	if err != nil {
		http.Error(w, "could not update appointment request", http.StatusServiceUnavailable)
		return
	}
	defer tx.Rollback()
	var currentStatus string
	var assignedTo sql.NullInt64
	err = tx.QueryRowContext(r.Context(), `
		SELECT status, assigned_to_user_id
		FROM public.appointment_requests WHERE id = $1 FOR UPDATE
	`, id).Scan(&currentStatus, &assignedTo)
	if errors.Is(err, sql.ErrNoRows) {
		http.Error(w, "appointment request not found", http.StatusNotFound)
		return
	}
	if err != nil {
		http.Error(w, "could not update appointment request", http.StatusServiceUnavailable)
		return
	}
	if staffView {
		if !assignedTo.Valid || assignedTo.Int64 != identity.ID ||
			!staffCanTransitionAppointment(currentStatus, input.Status) {
			http.Error(w, "forbidden: staff may update only assigned appointments", http.StatusForbidden)
			return
		}
	}
	if input.Status == "Assigned" && !assignedTo.Valid {
		http.Error(w, "assign a staff member before marking the request Assigned", http.StatusConflict)
		return
	}
	nextStatus := input.Status
	var nextAssignee any
	if assignedTo.Valid {
		nextAssignee = assignedTo.Int64
	}
	action := "appointment_status_changed"
	if staffView && input.Status == "Declined" {
		nextStatus = "Pending"
		nextAssignee = nil
		action = "appointment_assignment_declined"
	}
	result, err := tx.ExecContext(r.Context(), `
		UPDATE public.appointment_requests
		SET status = $1, assigned_to_user_id = $2, updated_at = NOW()
		WHERE id = $3
	`, nextStatus, nextAssignee, id)
	if err != nil {
		http.Error(w, "could not update appointment request", http.StatusServiceUnavailable)
		return
	}
	affected, err := result.RowsAffected()
	if err != nil {
		http.Error(w, "could not update appointment request", http.StatusServiceUnavailable)
		return
	}
	if affected == 0 {
		http.Error(w, "appointment request not found", http.StatusNotFound)
		return
	}
	if _, err := tx.ExecContext(r.Context(), `
		INSERT INTO admin_activity (action, appointment_request_id, details, actor_user_id)
		VALUES ($1, $2, $3, $4)
	`, action, id, nextStatus, adminActorID(r)); err != nil {
		http.Error(w, "could not record appointment activity", http.StatusServiceUnavailable)
		return
	}
	if err := tx.Commit(); err != nil {
		http.Error(w, "could not update appointment request", http.StatusServiceUnavailable)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": nextStatus})
}

func (s *server) assignAppointmentRequest(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		http.Error(w, "invalid appointment request id", http.StatusBadRequest)
		return
	}
	var input struct {
		AssignedToUserID json.RawMessage `json:"assignedToUserId"`
	}
	if err := decodeJSON(w, r, &input, 1024); err != nil || len(input.AssignedToUserID) == 0 {
		http.Error(w, "assignedToUserId must be provided", http.StatusBadRequest)
		return
	}
	var assigneeID *int64
	if string(input.AssignedToUserID) != "null" {
		var parsedID int64
		if err := json.Unmarshal(input.AssignedToUserID, &parsedID); err != nil || parsedID <= 0 {
			http.Error(w, "invalid assigned staff id", http.StatusBadRequest)
			return
		}
		assigneeID = &parsedID
	}
	tx, err := s.config.DB.BeginTx(r.Context(), nil)
	if err != nil {
		http.Error(w, "could not assign appointment request", http.StatusServiceUnavailable)
		return
	}
	defer tx.Rollback()
	if assigneeID != nil {
		var eligible bool
		err := tx.QueryRowContext(r.Context(), `
			SELECT role = 'staff' AND active AND setup_complete AND availability = 'active'
			FROM auth_users WHERE id = $1
		`, *assigneeID).Scan(&eligible)
		if errors.Is(err, sql.ErrNoRows) || err == nil && !eligible {
			http.Error(w, "select an active staff account that has completed setup", http.StatusBadRequest)
			return
		}
		if err != nil {
			http.Error(w, "could not verify staff account", http.StatusServiceUnavailable)
			return
		}
	}
	var requestID int64
	err = tx.QueryRowContext(r.Context(), `
		UPDATE public.appointment_requests
		SET assigned_to_user_id = $1,
			status = CASE WHEN $1::BIGINT IS NULL THEN 'Pending' ELSE 'Assigned' END,
			updated_at = NOW()
		WHERE id = $2
		RETURNING id
	`, assigneeID, id).Scan(&requestID)
	if errors.Is(err, sql.ErrNoRows) {
		http.Error(w, "appointment request not found", http.StatusNotFound)
		return
	}
	if err != nil {
		http.Error(w, "could not assign appointment request", http.StatusServiceUnavailable)
		return
	}
	details := "unassigned"
	if assigneeID != nil {
		details = fmt.Sprintf("staff_user_id=%d", *assigneeID)
	}
	if _, err := tx.ExecContext(r.Context(), `
		INSERT INTO admin_activity (action, appointment_request_id, details, actor_user_id)
		VALUES ('appointment_assigned', $1, $2, $3)
	`, requestID, details, adminActorID(r)); err != nil {
		http.Error(w, "could not record appointment assignment", http.StatusServiceUnavailable)
		return
	}
	if err := tx.Commit(); err != nil {
		http.Error(w, "could not assign appointment request", http.StatusServiceUnavailable)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func parseReportRange(fromValue, toValue string) (time.Time, time.Time, error) {
	const dateLayout = "2006-01-02"
	from, err := time.Parse(dateLayout, fromValue)
	if err != nil {
		return time.Time{}, time.Time{}, errors.New("from and to must be valid dates in YYYY-MM-DD format")
	}
	to, err := time.Parse(dateLayout, toValue)
	if err != nil {
		return time.Time{}, time.Time{}, errors.New("from and to must be valid dates in YYYY-MM-DD format")
	}
	if to.Before(from) {
		return time.Time{}, time.Time{}, errors.New("to date must be on or after from date")
	}
	if to.Sub(from) > 365*24*time.Hour {
		return time.Time{}, time.Time{}, errors.New("report range cannot exceed 366 days")
	}
	return from, to, nil
}

func validRequestStatus(status string) bool {
	return status == "new" || status == "contacted" || status == "closed"
}

func validAppointmentRequestStatus(status string) bool {
	switch status {
	case "Pending", "Under Review", "Assigned", "Accepted", "Confirmed",
		"Rescheduled", "Completed", "Cancelled", "Declined":
		return true
	default:
		return false
	}
}

func staffCanTransitionAppointment(current, next string) bool {
	switch current {
	case "Assigned":
		return next == "Accepted" || next == "Declined"
	case "Accepted", "Confirmed", "Rescheduled":
		return next == "Confirmed" || next == "Rescheduled" || next == "Completed"
	default:
		return false
	}
}

func (s *server) readPythonHealth(ctx context.Context, services *[]serviceState) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(s.config.AnalyticsURL, "/")+"/healthz", nil)
	if err != nil || s.config.AnalyticsURL == "" {
		*services = append(*services, serviceState{Name: "Python analytics", Status: "unavailable"})
		return
	}
	response, err := s.httpClient.Do(request)
	if err != nil {
		*services = append(*services, serviceState{Name: "Python analytics", Status: "unavailable"})
		return
	}
	defer response.Body.Close()
	status := "healthy"
	if response.StatusCode != http.StatusOK {
		status = "unavailable"
	}
	*services = append(*services, serviceState{Name: "Python analytics", Status: status})
}

func (s *server) readTrafficSummary(ctx context.Context, result *adminOverview) {
	if s.config.AnalyticsURL == "" || s.config.InternalAnalyticsToken == "" {
		return
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(s.config.AnalyticsURL, "/")+"/internal/analytics/summary", nil)
	if err != nil {
		return
	}
	request.Header.Set("X-Internal-Analytics-Key", s.config.InternalAnalyticsToken)
	response, err := s.httpClient.Do(request)
	if err != nil {
		log.Printf("python analytics request failed")
		return
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		log.Printf("python analytics returned status %d", response.StatusCode)
		return
	}
	var summary struct {
		PeriodDays int   `json:"period_days"`
		TotalViews int64 `json:"total_views"`
		TopPages   []struct {
			PagePath string `json:"page_path"`
			Views    int64  `json:"views"`
		} `json:"top_pages"`
	}
	if err := json.NewDecoder(io.LimitReader(response.Body, 64*1024)).Decode(&summary); err != nil {
		log.Printf("could not decode Python analytics summary")
		return
	}
	result.Traffic.PeriodDays = summary.PeriodDays
	result.Traffic.Status = "healthy"
	result.Traffic.TotalViews = summary.TotalViews
	result.Traffic.TopPages = make([]pageView, 0, len(summary.TopPages))
	for _, page := range summary.TopPages {
		result.Traffic.TopPages = append(result.Traffic.TopPages, pageView{PagePath: page.PagePath, Views: page.Views})
	}
}

func (s *server) developmentOnly(w http.ResponseWriter) bool {
	if s.config.Environment == "development" {
		return true
	}
	http.Error(w, "feature is disabled outside local development", http.StatusServiceUnavailable)
	return false
}

func (s *server) authorized(r *http.Request) bool {
	const prefix = "Bearer "
	header := r.Header.Get("Authorization")
	if !strings.HasPrefix(header, prefix) {
		return false
	}
	provided := strings.TrimPrefix(header, prefix)
	expectedHash := sha256.Sum256([]byte(s.config.AdminToken))
	providedHash := sha256.Sum256([]byte(provided))
	return subtle.ConstantTimeCompare(providedHash[:], expectedHash[:]) == 1
}

func (s *server) devTokenConfigured() bool {
	return len(s.config.AdminToken) >= 32 && !strings.HasPrefix(s.config.AdminToken, "replace-with-")
}

func (s *server) authorizeAppointmentProxy(w http.ResponseWriter, r *http.Request) bool {
	if s.config.Environment == "development" {
		if !s.devTokenConfigured() {
			http.Error(w, "local admin access must be configured before accepting requests", http.StatusServiceUnavailable)
			return false
		}
		return true
	}
	if s.config.Environment != "production" || !validIntakeProxyToken(s.config.IntakeProxyToken) {
		http.Error(w, "appointment intake is not configured", http.StatusServiceUnavailable)
		return false
	}
	expectedHash := sha256.Sum256([]byte(s.config.IntakeProxyToken))
	providedHash := sha256.Sum256([]byte(r.Header.Get("X-Intake-Proxy-Token")))
	if subtle.ConstantTimeCompare(providedHash[:], expectedHash[:]) != 1 {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return false
	}
	return true
}

func validIntakeProxyToken(token string) bool {
	return len(token) >= 32 && !strings.HasPrefix(token, "replace-with-")
}

func (s *server) allowAppointmentRequest(r *http.Request) bool {
	s.rateMu.Lock()
	defer s.rateMu.Unlock()
	now := time.Now()
	if s.rateBuckets == nil {
		s.rateBuckets = make(map[string]requestRateBucket)
	}
	clientIP := appointmentClientIP(r)
	bucket, exists := s.rateBuckets[clientIP]
	if exists && now.Sub(bucket.start) < time.Minute {
		if bucket.count >= 20 {
			return false
		}
		bucket.count++
		s.rateBuckets[clientIP] = bucket
		return true
	}
	if !exists && len(s.rateBuckets) >= 10000 {
		for ip, current := range s.rateBuckets {
			if now.Sub(current.start) >= time.Minute {
				delete(s.rateBuckets, ip)
			}
		}
		if len(s.rateBuckets) >= 10000 {
			return false
		}
	}
	s.rateBuckets[clientIP] = requestRateBucket{start: now, count: 1}
	return true
}

func appointmentClientIP(r *http.Request) string {
	forwardedIPs := strings.Split(r.Header.Get("X-Real-IP"), ",")
	clientIP := strings.TrimSpace(forwardedIPs[len(forwardedIPs)-1])
	if net.ParseIP(clientIP) != nil {
		return clientIP
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err == nil && net.ParseIP(host) != nil {
		return host
	}
	if net.ParseIP(r.RemoteAddr) != nil {
		return r.RemoteAddr
	}
	return "unknown"
}

func validText(value string, maximum int) bool {
	return utf8.ValidString(value) && !strings.ContainsRune(value, '\x00') &&
		utf8.RuneCountInString(value) <= maximum
}

func validPersonName(value string) bool {
	hasLetter := false
	expectLetter := true
	for _, character := range value {
		switch {
		case unicode.IsLetter(character):
			hasLetter = true
			expectLetter = false
		case unicode.IsMark(character):
			if expectLetter || !hasLetter {
				return false
			}
		case (unicode.IsSpace(character) && !unicode.IsControl(character)) ||
			strings.ContainsRune("'’.-‐‑", character):
			if expectLetter {
				return false
			}
			expectLetter = true
		default:
			return false
		}
	}
	return hasLetter && !expectLetter
}

func validPhoneCountryISO2(value string) bool {
	if len(value) != 2 {
		return false
	}
	for _, character := range value {
		if character < 'A' || character > 'Z' {
			return false
		}
	}
	return true
}

func validPhoneCountryCode(value string) bool {
	if len(value) < 2 || len(value) > 4 || value[0] != '+' || value[1] == '0' {
		return false
	}
	for _, character := range value[1:] {
		if character < '0' || character > '9' {
			return false
		}
	}
	return true
}

func validPhoneE164(value string) bool {
	if len(value) < 8 || len(value) > 16 || value[0] != '+' || value[1] == '0' {
		return false
	}
	for _, character := range value[1:] {
		if character < '0' || character > '9' {
			return false
		}
	}
	return true
}

func validPhone(phone string) bool {
	digits := 0
	for _, character := range phone {
		switch {
		case character >= '0' && character <= '9':
			digits++
		case character == '+' || character == '-' || character == '(' || character == ')' || character == ' ':
		default:
			return false
		}
	}
	return digits >= 7 && digits <= 20 && len(phone) <= 32
}

func validEmail(value string) bool {
	if len(value) > 254 || strings.ContainsAny(value, "\r\n") {
		return false
	}
	address, err := mail.ParseAddress(value)
	return err == nil && address.Address == value
}

func validCareType(value string) bool {
	switch value {
	case "Personal care", "Skilled nursing", "Companion care", "Recovery at home", "Not sure yet":
		return true
	default:
		return false
	}
}

func validWhoNeedsCare(value string) bool {
	switch value {
	case "Myself", "A family member", "A friend or loved one", "Someone else":
		return true
	default:
		return false
	}
}

func validAppointmentTime(value string) bool {
	switch value {
	case "", "Morning", "Afternoon", "Evening", "Flexible":
		return true
	default:
		return false
	}
}

func validPagePath(value string) bool {
	switch value {
	case "/", "/services", "/about", "/contact", "/appointment":
		return true
	default:
		return false
	}
}

func decodeJSON(w http.ResponseWriter, r *http.Request, destination any, limit int64) error {
	contentType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || contentType != "application/json" {
		return errors.New("content type must be application/json")
	}
	r.Body = http.MaxBytesReader(w, r.Body, limit)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(destination); err != nil {
		return err
	}
	var extra any
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		return errors.New("request body must contain one JSON value")
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(value); err != nil {
		fmt.Fprintln(os.Stderr, "encode response:", err)
	}
}

func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Cache-Control", "no-store")
		next.ServeHTTP(w, r)
	})
}
