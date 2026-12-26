package httpapi

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"database/sql/driver"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestHealth(t *testing.T) {
	response := httptest.NewRecorder()
	New().ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/healthz", nil))

	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusOK)
	}

	if got := response.Header().Get("Content-Type"); got != "application/json" {
		t.Fatalf("content type = %q, want application/json", got)
	}

	var body struct {
		Status  string `json:"status"`
		Service string `json:"service"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode health response: %v", err)
	}
	if body.Status != "ok" || body.Service != "go-api" {
		t.Fatalf("health response = %+v, want status ok and service go-api", body)
	}
}

func TestHealthRejectsOtherMethods(t *testing.T) {
	response := httptest.NewRecorder()
	New().ServeHTTP(response, httptest.NewRequest(http.MethodPost, "/healthz", nil))

	if response.Code != http.StatusMethodNotAllowed {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusMethodNotAllowed)
	}
	if got := response.Header().Get("Allow"); got != "GET, HEAD" {
		t.Fatalf("Allow = %q, want GET, HEAD", got)
	}
}

func TestAdminIsDisabledOutsideDevelopment(t *testing.T) {
	response := httptest.NewRecorder()
	NewWithConfig(Config{Environment: "production"}).ServeHTTP(
		response,
		httptest.NewRequest(http.MethodGet, "/admin/overview", nil),
	)

	if response.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusServiceUnavailable)
	}
}

func TestAdminRequiresBearerToken(t *testing.T) {
	handler := NewWithConfig(Config{
		Environment: "development",
		AdminToken:  "this-is-a-long-enough-local-development-token",
	})
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/admin/overview", nil))

	if response.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusUnauthorized)
	}
}

func TestAdminPageViewRequiresBearerToken(t *testing.T) {
	handler := NewWithConfig(Config{
		Environment: "development",
		AdminToken:  "this-is-a-long-enough-local-development-token",
	})
	request := httptest.NewRequest(http.MethodPost, "/admin/page-view", strings.NewReader(`{"page":"overview"}`))
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)

	if response.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusUnauthorized)
	}
}

func TestAdminActivityRequiresBearerToken(t *testing.T) {
	handler := NewWithConfig(Config{
		Environment: "development",
		AdminToken:  "this-is-a-long-enough-local-development-token",
	})
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(
		http.MethodGet,
		"/admin/activity?from=2026-10-01&to=2026-10-31",
		nil,
	))

	if response.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusUnauthorized)
	}
}

func TestValidAdminPage(t *testing.T) {
	for _, page := range []string{"overview", "bookings", "staff", "reports"} {
		if !validAdminPage(page) {
			t.Errorf("validAdminPage(%q) = false, want true", page)
		}
	}
	for _, page := range []string{"", "pending", "../reports", "staff?all=true"} {
		if validAdminPage(page) {
			t.Errorf("validAdminPage(%q) = true, want false", page)
		}
	}
}

func TestRecordAdminPageViewRejectsUnknownSection(t *testing.T) {
	request := httptest.NewRequest(http.MethodPost, "/admin/page-view", strings.NewReader(`{"page":"../reports"}`))
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	(&server{}).recordAdminPageView(response, request)

	if response.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusBadRequest)
	}
}

func TestParseReportRange(t *testing.T) {
	tests := []struct {
		name    string
		from    string
		to      string
		wantErr bool
	}{
		{name: "valid range", from: "2026-10-01", to: "2026-10-26"},
		{name: "same day", from: "2026-10-26", to: "2026-10-26"},
		{name: "invalid date", from: "2026-02-30", to: "2026-03-01", wantErr: true},
		{name: "missing date", from: "2026-10-01", wantErr: true},
		{name: "reversed range", from: "2026-10-27", to: "2026-10-26", wantErr: true},
		{name: "range too long", from: "2025-10-25", to: "2026-10-26", wantErr: true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			from, to, err := parseReportRange(test.from, test.to)
			if (err != nil) != test.wantErr {
				t.Fatalf("parseReportRange() error = %v, wantErr %t", err, test.wantErr)
			}
			if err == nil && (from.Location() != time.UTC || to.Location() != time.UTC) {
				t.Fatalf("parsed dates should be UTC; got %v and %v", from.Location(), to.Location())
			}
		})
	}
}

func TestAdminReportIncludesApprovedAppointmentsForAppointmentDateRange(t *testing.T) {
	connector := &adminReportConnector{}
	db := sql.OpenDB(connector)
	defer db.Close()

	request := httptest.NewRequest(
		http.MethodGet,
		"/admin/report?from=2026-11-17&to=2026-11-17&monitoring=1",
		nil,
	)
	response := httptest.NewRecorder()
	(&server{config: Config{DB: db}}).adminReport(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d: %s", response.Code, http.StatusOK, response.Body.String())
	}

	var report adminReport
	if err := json.Unmarshal(response.Body.Bytes(), &report); err != nil {
		t.Fatalf("decode report: %v", err)
	}
	if report.TotalAppointments != 1 || report.AppointmentCounts["Confirmed"] != 1 {
		t.Fatalf("appointment totals = %d, counts = %v; want one confirmed appointment", report.TotalAppointments, report.AppointmentCounts)
	}
	if len(report.AppointmentRequests) != 1 {
		t.Fatalf("appointment requests = %d, want 1", len(report.AppointmentRequests))
	}
	booking := report.AppointmentRequests[0]
	if booking.ID != 21 || booking.FirstName != "Ada" || booking.PrimaryService != "Personal care" ||
		booking.PreferredDate == nil || *booking.PreferredDate != "2026-11-17" ||
		booking.PreferredTime == nil || *booking.PreferredTime != "Morning" ||
		booking.AssignedToName != "Sam Staff" || booking.AdditionalNotes != "Front door" {
		t.Fatalf("appointment details = %+v, want the fixture booking details", booking)
	}

	if !strings.Contains(connector.appointmentQuery, "ar.preferred_date >= $1 AND ar.preferred_date <= $2") ||
		!strings.Contains(connector.appointmentQuery, "ar.status IN ('Confirmed', 'Rescheduled', 'Completed')") {
		t.Fatalf("appointment query does not enforce the chosen date/status criteria: %s", connector.appointmentQuery)
	}
	if len(connector.appointmentArgs) != 2 {
		t.Fatalf("appointment query args = %d, want 2", len(connector.appointmentArgs))
	}
	from, fromOK := connector.appointmentArgs[0].Value.(time.Time)
	to, toOK := connector.appointmentArgs[1].Value.(time.Time)
	wantDate := time.Date(2026, time.November, 17, 0, 0, 0, 0, time.UTC)
	if !fromOK || !toOK || !from.Equal(wantDate) || !to.Equal(wantDate) {
		t.Fatalf("appointment date args = %v, %v; want %v for both", connector.appointmentArgs[0].Value, connector.appointmentArgs[1].Value, wantDate)
	}
}

func TestValidRequestStatus(t *testing.T) {
	for _, status := range []string{"new", "contacted", "closed"} {
		if !validRequestStatus(status) {
			t.Errorf("validRequestStatus(%q) = false, want true", status)
		}
	}
	for _, status := range []string{"", "pending", "New"} {
		if validRequestStatus(status) {
			t.Errorf("validRequestStatus(%q) = true, want false", status)
		}
	}
}

func TestValidPersonName(t *testing.T) {
	for _, name := range []string{"Amina", "Jean-Pierre", "O’Connor", "María del Carmen", "李小龍"} {
		if !validPersonName(name) {
			t.Errorf("validPersonName(%q) = false, want true", name)
		}
	}
	for _, name := range []string{"", "123", "John3", "A@", "-Smith", "Smith-"} {
		if validPersonName(name) {
			t.Errorf("validPersonName(%q) = true, want false", name)
		}
	}
}

func TestCallRequestRejectsInvalidInput(t *testing.T) {
	handler := NewWithConfig(Config{
		Environment: "development",
		AdminToken:  "this-is-a-long-enough-local-development-token",
	})
	request := httptest.NewRequest(
		http.MethodPost,
		"/appointments",
		strings.NewReader(`{"firstName":"","lastName":"","phone":"123","email":"not-an-email","careType":"unknown"}`),
	)
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)

	if response.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusBadRequest)
	}
}

func TestDevelopmentOnlyEndpointDisabledWithoutDevelopmentMode(t *testing.T) {
	handler := NewWithConfig(Config{Environment: "production"})
	request := httptest.NewRequest(
		http.MethodPost,
		"/analytics/pageview",
		strings.NewReader(`{"pagePath":"/"}`),
	)
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)

	if response.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusServiceUnavailable)
	}
}

func TestTOTPVerificationAndReplayPrevention(t *testing.T) {
	secret := []byte("12345678901234567890")
	now := time.Unix(59, 0)
	code := totpCode(secret, now.Unix()/30)
	if code != "287082" {
		t.Fatalf("TOTP code = %q, want 287082", code)
	}
	step, ok := verifyTOTP(secret, code, now, -1)
	if !ok || step != now.Unix()/30 {
		t.Fatalf("verifyTOTP() = (%d, %t), want matching step", step, ok)
	}
	if _, ok := verifyTOTP(secret, code, now, step); ok {
		t.Fatal("verifyTOTP accepted a previously used step")
	}
	currentStep := now.Unix() / 30
	for _, offset := range []int64{-1, 1} {
		windowCode := totpCode(secret, currentStep+offset)
		if _, ok := verifyTOTP(secret, windowCode, now, -1); !ok {
			t.Errorf("verifyTOTP rejected allowed step offset %d", offset)
		}
	}
	if _, ok := verifyTOTP(secret, "12x082", now, -1); ok {
		t.Fatal("verifyTOTP accepted a non-numeric code")
	}
}

func TestAdminRoleAndCSRFValidation(t *testing.T) {
	if !isAdminRole("admin") || isAdminRole("staff") || isAdminRole("unknown") {
		t.Fatal("administrator role check did not distinguish admin from other roles")
	}
	token := "random-csrf-token"
	hash := sha256.Sum256([]byte(token))
	if !csrfTokenMatches(token, hash[:]) {
		t.Fatal("csrfTokenMatches rejected a valid token")
	}
	if csrfTokenMatches("different-token", hash[:]) || csrfTokenMatches("", hash[:]) {
		t.Fatal("csrfTokenMatches accepted an invalid token")
	}
}

func TestCSRFTokenStablePerSession(t *testing.T) {
	sessionToken := base64.RawURLEncoding.EncodeToString([]byte(strings.Repeat("s", 32)))
	first := deriveCSRFToken(sessionToken)
	second := deriveCSRFToken(sessionToken)
	if first == "" || first != second {
		t.Fatalf("CSRF token not stable: first %q, second %q", first, second)
	}
	hash := sha256.Sum256([]byte(first))
	if !csrfTokenMatches(second, hash[:]) {
		t.Fatal("stable CSRF token does not match stored hash")
	}
	otherSession := base64.RawURLEncoding.EncodeToString([]byte(strings.Repeat("t", 32)))
	if first == deriveCSRFToken(otherSession) {
		t.Fatal("different session tokens derived the same CSRF token")
	}
}

func TestFailedLoginThrottleIdentityAndAdminDeactivationPolicy(t *testing.T) {
	if string(hashNormalizedEmail("Staff@Example.com")) != string(hashNormalizedEmail(" staff@example.com ")) {
		t.Fatal("normalized email did not produce a stable throttle key")
	}
	if string(hashNormalizedEmail("staff@example.com")) == string(hashNormalizedEmail("admin@example.com")) {
		t.Fatal("different emails produced the same throttle key")
	}
	if loginFailureLimit < 2 || loginFailureWindow <= 0 {
		t.Fatal("login failure throttle is not configured")
	}
	if mayDeactivateLastAdmin(true, 1) {
		t.Fatal("last active administrator can be deactivated")
	}
	if !mayDeactivateLastAdmin(true, 2) || !mayDeactivateLastAdmin(false, 1) {
		t.Fatal("administrator deactivation policy rejected a safe operation")
	}
}

func TestSchemaMigrationSequence(t *testing.T) {
	for _, table := range []string{"call_requests", "page_views_daily", "admin_activity"} {
		if !strings.Contains(DashboardSchemaMigration, "CREATE TABLE IF NOT EXISTS "+table) {
			t.Errorf("dashboard migration does not create %s", table)
		}
	}
	if !strings.Contains(AppointmentRequestsSchemaMigration, "CREATE TABLE IF NOT EXISTS public.appointment_requests") {
		t.Fatal("appointment migration does not create appointment_requests")
	}
	migrations := schemaMigrationSequence()
	if !strings.Contains(StaffPortalSchemaMigration, "CREATE TABLE IF NOT EXISTS auth_user_invitations") {
		t.Fatal("staff portal migration does not create invitation tokens")
	}
	if len(migrations) != 4 ||
		migrations[0] != DashboardSchemaMigration ||
		migrations[1] != AuthSchemaMigration ||
		migrations[2] != AppointmentRequestsSchemaMigration ||
		migrations[3] != StaffPortalSchemaMigration {
		t.Fatalf("migration sequence = %#v, want dashboard, auth, appointment, and staff portal schemas", migrations)
	}
}

func TestStaffAppointmentStatusTransitions(t *testing.T) {
	tests := []struct {
		current string
		next    string
		want    bool
	}{
		{current: "Assigned", next: "Accepted", want: true},
		{current: "Assigned", next: "Declined", want: true},
		{current: "Assigned", next: "Completed", want: false},
		{current: "Accepted", next: "Confirmed", want: true},
		{current: "Confirmed", next: "Rescheduled", want: true},
		{current: "Rescheduled", next: "Completed", want: true},
		{current: "Pending", next: "Accepted", want: false},
		{current: "Completed", next: "Confirmed", want: false},
	}
	for _, test := range tests {
		if got := staffCanTransitionAppointment(test.current, test.next); got != test.want {
			t.Errorf("staffCanTransitionAppointment(%q, %q) = %t, want %t", test.current, test.next, got, test.want)
		}
	}
}

func TestValidSetupPassword(t *testing.T) {
	tests := []struct {
		password string
		want     bool
	}{
		{password: "long-enough-password", want: true},
		{password: "short", want: false},
		{password: strings.Repeat("a", 73), want: false},
		{password: strings.Repeat("密碼", 6), want: true},
		{password: strings.Repeat("密", 25), want: false},
	}
	for _, test := range tests {
		if got := validSetupPassword(test.password); got != test.want {
			t.Errorf("validSetupPassword(%q) = %t, want %t", test.password, got, test.want)
		}
	}
}

func TestAppointmentRequestAllowsOptionalSchedule(t *testing.T) {
	handler := NewWithConfig(Config{
		Environment: "development",
		AdminToken:  "this-is-a-long-enough-local-development-token",
	})
	request := httptest.NewRequest(http.MethodPost, "/appointments", strings.NewReader(
		`{"firstName":"Jane","lastName":"O’Connor","phoneCountryIso2":"GB","phoneCountryCode":"+44","phoneNumber":"07123 456789","phoneE164":"+447123456789","email":"jane@example.com","whoNeedsCare":"Myself","primaryService":"Personal care","preferredDate":"","preferredTime":"","additionalNotes":""}`,
	))
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)

	if response.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want %d (valid optional schedule should reach database check)", response.Code, http.StatusServiceUnavailable)
	}
}

func TestProductionAppointmentRequiresProxyToken(t *testing.T) {
	handler := NewWithConfig(Config{
		Environment:      "production",
		IntakeProxyToken: "this-is-a-long-enough-private-proxy-token",
	})
	body := `{"firstName":"Jane","lastName":"O’Connor","phoneCountryIso2":"GB","phoneCountryCode":"+44","phoneNumber":"07123 456789","phoneE164":"+447123456789","email":"jane@example.com","whoNeedsCare":"Myself","primaryService":"Personal care","preferredDate":"","preferredTime":"","additionalNotes":""}`

	request := httptest.NewRequest(http.MethodPost, "/appointments", strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusUnauthorized {
		t.Fatalf("status without proxy token = %d, want %d", response.Code, http.StatusUnauthorized)
	}

	request = httptest.NewRequest(http.MethodPost, "/appointments", strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("X-Intake-Proxy-Token", "this-is-a-long-enough-private-proxy-token")
	response = httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusServiceUnavailable {
		t.Fatalf("status with proxy token = %d, want %d (request should reach database check)", response.Code, http.StatusServiceUnavailable)
	}
}

func TestAppointmentRateLimitIsPerClientIP(t *testing.T) {
	s := &server{}
	for attempt := 0; attempt < 20; attempt++ {
		request := httptest.NewRequest(http.MethodPost, "/appointments", nil)
		request.Header.Set("X-Real-IP", "203.0.113.1")
		if !s.allowAppointmentRequest(request) {
			t.Fatalf("request %d from first client was unexpectedly limited", attempt+1)
		}
	}
	request := httptest.NewRequest(http.MethodPost, "/appointments", nil)
	request.Header.Set("X-Real-IP", "203.0.113.1")
	if s.allowAppointmentRequest(request) {
		t.Fatal("21st request from the same client was not limited")
	}

	request = httptest.NewRequest(http.MethodPost, "/appointments", nil)
	request.Header.Set("X-Real-IP", "203.0.113.2")
	if !s.allowAppointmentRequest(request) {
		t.Fatal("request from a different client was unexpectedly limited")
	}
}

func TestAppointmentClientIPUsesRightmostForwardedAddress(t *testing.T) {
	request := httptest.NewRequest(http.MethodPost, "/appointments", nil)
	request.Header.Set("X-Real-IP", "198.51.100.23, 203.0.113.42")
	if got := appointmentClientIP(request); got != "203.0.113.42" {
		t.Fatalf("appointmentClientIP() = %q, want rightmost forwarded IP", got)
	}
}

func TestSessionCookieSecurityAttributes(t *testing.T) {
	recorder := httptest.NewRecorder()
	s := &server{config: Config{Environment: "production"}}
	s.setSessionCookie(recorder, "session-value", time.Now().Add(time.Hour))
	cookies := recorder.Result().Cookies()
	if len(cookies) != 1 {
		t.Fatalf("cookies = %d, want 1", len(cookies))
	}
	cookie := cookies[0]
	if !cookie.HttpOnly || !cookie.Secure || cookie.SameSite != http.SameSiteStrictMode {
		t.Fatalf("session cookie has insecure attributes: %+v", cookie)
	}
}

type authSessionConnector struct {
	role     string
	csrfHash []byte
}

func (connector authSessionConnector) Connect(context.Context) (driver.Conn, error) {
	return authSessionConn{connector: connector}, nil
}

func (connector authSessionConnector) Driver() driver.Driver {
	return authSessionDriver{connector: connector}
}

type authSessionDriver struct {
	connector authSessionConnector
}

func (sessionDriver authSessionDriver) Open(string) (driver.Conn, error) {
	return sessionDriver.connector.Connect(context.Background())
}

type authSessionConn struct {
	connector authSessionConnector
}

func (authSessionConn) Prepare(string) (driver.Stmt, error) {
	return nil, errors.New("not implemented")
}

func (authSessionConn) Close() error { return nil }

func (authSessionConn) Begin() (driver.Tx, error) {
	return nil, errors.New("not implemented")
}

func (connection authSessionConn) QueryContext(context.Context, string, []driver.NamedValue) (driver.Rows, error) {
	return &authSessionRows{
		values: []driver.Value{
			int64(12), "staff@example.com", connection.connector.role,
			"Sam", "Staff", "Care Coordinator", "Care", connection.connector.csrfHash,
		},
	}, nil
}

type authSessionRows struct {
	read   bool
	values []driver.Value
}

func (authSessionRows) Columns() []string {
	return []string{"id", "email", "role", "first_name", "last_name", "job_title", "department", "csrf_hash"}
}
func (authSessionRows) Close() error { return nil }

func (rows *authSessionRows) Next(destination []driver.Value) error {
	if rows.read {
		return io.EOF
	}
	rows.read = true
	copy(destination, rows.values)
	return nil
}

func TestAdminUserRoutesRequireSessionAdminAndCSRF(t *testing.T) {
	csrf := "csrf-secret"
	csrfHash := sha256.Sum256([]byte(csrf))
	sessionToken := base64.RawURLEncoding.EncodeToString([]byte(strings.Repeat("x", 32)))
	csrf = deriveCSRFToken(sessionToken)
	csrfHash = sha256.Sum256([]byte(csrf))
	newHandler := func(role string) (http.HandlerFunc, func()) {
		db := sql.OpenDB(authSessionConnector{role: role, csrfHash: csrfHash[:]})
		s := &server{config: Config{DB: db, Environment: "production"}}
		return s.adminUsers(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusNoContent)
		}), func() { _ = db.Close() }
	}

	staffHandler, closeStaff := newHandler("staff")
	defer closeStaff()
	staffRequest := httptest.NewRequest(http.MethodGet, "/auth/users", nil)
	staffRequest.AddCookie(&http.Cookie{Name: sessionCookieName, Value: sessionToken})
	staffResponse := httptest.NewRecorder()
	staffHandler.ServeHTTP(staffResponse, staffRequest)
	if staffResponse.Code != http.StatusForbidden {
		t.Fatalf("staff user-management status = %d, want %d", staffResponse.Code, http.StatusForbidden)
	}

	adminHandler, closeAdmin := newHandler("admin")
	defer closeAdmin()
	mutation := httptest.NewRequest(http.MethodPost, "/auth/users", nil)
	mutation.AddCookie(&http.Cookie{Name: sessionCookieName, Value: sessionToken})
	mutationResponse := httptest.NewRecorder()
	adminHandler.ServeHTTP(mutationResponse, mutation)
	if mutationResponse.Code != http.StatusForbidden {
		t.Fatalf("mutation without CSRF status = %d, want %d", mutationResponse.Code, http.StatusForbidden)
	}

	mutation = httptest.NewRequest(http.MethodPost, "/auth/users", nil)
	mutation.AddCookie(&http.Cookie{Name: sessionCookieName, Value: sessionToken})
	mutation.Header.Set("X-CSRF-Token", csrf)
	mutationResponse = httptest.NewRecorder()
	adminHandler.ServeHTTP(mutationResponse, mutation)
	if mutationResponse.Code != http.StatusNoContent {
		t.Fatalf("authenticated admin mutation status = %d, want %d", mutationResponse.Code, http.StatusNoContent)
	}
}

func TestDevelopmentAdminTokenTakesPrecedenceOverStaffSessionCookie(t *testing.T) {
	sessionToken := base64.RawURLEncoding.EncodeToString([]byte(strings.Repeat("x", 32)))
	db := sql.OpenDB(authSessionConnector{role: "staff"})
	defer db.Close()
	s := &server{config: Config{
		DB:          db,
		Environment: "development",
		AdminToken:  "this-is-a-long-enough-local-development-token",
	}}
	handler := s.adminUsers(func(w http.ResponseWriter, r *http.Request) {
		if _, ok := r.Context().Value(sessionIdentityKey{}).(authIdentity); ok {
			t.Error("development token request unexpectedly used the staff session")
		}
		w.WriteHeader(http.StatusNoContent)
	})
	request := httptest.NewRequest(http.MethodGet, "/auth/users", nil)
	request.Header.Set("Authorization", "Bearer this-is-a-long-enough-local-development-token")
	request.AddCookie(&http.Cookie{Name: sessionCookieName, Value: sessionToken})
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusNoContent {
		t.Fatalf("admin user-list status = %d, want %d", response.Code, http.StatusNoContent)
	}

	handler = s.admin(func(w http.ResponseWriter, r *http.Request) {
		if _, ok := r.Context().Value(sessionIdentityKey{}).(authIdentity); ok {
			t.Error("development token request unexpectedly used the staff session")
		}
		w.WriteHeader(http.StatusNoContent)
	})
	request = httptest.NewRequest(http.MethodGet, "/admin/overview", nil)
	request.Header.Set("Authorization", "Bearer this-is-a-long-enough-local-development-token")
	request.AddCookie(&http.Cookie{Name: sessionCookieName, Value: sessionToken})
	response = httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusNoContent {
		t.Fatalf("admin overview status = %d, want %d", response.Code, http.StatusNoContent)
	}
}

type loginThrottleConnector struct {
	mu       sync.Mutex
	attempts int
	emailKey []byte
}

func (connector *loginThrottleConnector) Connect(context.Context) (driver.Conn, error) {
	return loginThrottleConn{connector: connector}, nil
}

func (connector *loginThrottleConnector) Driver() driver.Driver {
	return loginThrottleDriver{connector: connector}
}

type loginThrottleDriver struct {
	connector *loginThrottleConnector
}

func (loginDriver loginThrottleDriver) Open(string) (driver.Conn, error) {
	return loginDriver.connector.Connect(context.Background())
}

type loginThrottleConn struct {
	connector *loginThrottleConnector
}

func (loginThrottleConn) Prepare(string) (driver.Stmt, error) {
	return nil, errors.New("not implemented")
}

func (loginThrottleConn) Close() error { return nil }

func (loginThrottleConn) Begin() (driver.Tx, error) {
	return nil, errors.New("not implemented")
}

func (connection loginThrottleConn) QueryContext(_ context.Context, query string, args []driver.NamedValue) (driver.Rows, error) {
	connection.connector.mu.Lock()
	defer connection.connector.mu.Unlock()
	switch {
	case strings.Contains(query, "FROM auth_login_attempts"):
		return &loginThrottleRows{
			columns: []string{"blocked"},
			values:  []driver.Value{connection.connector.attempts >= loginFailureLimit},
		}, nil
	case strings.Contains(query, "FROM auth_users WHERE email"):
		return &loginThrottleRows{columns: []string{"id", "password_hash", "active", "totp_enabled"}}, nil
	case strings.Contains(query, "INSERT INTO auth_login_attempts"):
		if len(args) != 2 {
			return nil, errors.New("unexpected login throttle query arguments")
		}
		key, ok := args[0].Value.([]byte)
		if !ok || len(key) != sha256.Size {
			return nil, errors.New("email throttle key must be a SHA-256 digest")
		}
		connection.connector.emailKey = append([]byte(nil), key...)
		connection.connector.attempts++
		return &loginThrottleRows{
			columns: []string{"blocked"},
			values:  []driver.Value{connection.connector.attempts >= loginFailureLimit},
		}, nil
	default:
		return nil, errors.New("unexpected login query")
	}
}

type loginThrottleRows struct {
	columns []string
	values  []driver.Value
	read    bool
}

func (rows *loginThrottleRows) Columns() []string { return rows.columns }
func (rows *loginThrottleRows) Close() error      { return nil }

func (rows *loginThrottleRows) Next(destination []driver.Value) error {
	if rows.read || len(rows.values) == 0 {
		return io.EOF
	}
	rows.read = true
	copy(destination, rows.values)
	return nil
}

func TestFailedLoginThrottleIncludesUnknownAccounts(t *testing.T) {
	connector := &loginThrottleConnector{}
	db := sql.OpenDB(connector)
	defer db.Close()
	handler := NewWithConfig(Config{DB: db, Environment: "production", TOTPEncryptionKey: make([]byte, 32)})

	for attempt := 1; attempt <= loginFailureLimit+1; attempt++ {
		request := httptest.NewRequest(http.MethodPost, "/auth/login",
			strings.NewReader(`{"email":"missing@example.com","password":"wrong-password"}`))
		request.Header.Set("Content-Type", "application/json")
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		want := http.StatusUnauthorized
		if attempt >= loginFailureLimit {
			want = http.StatusTooManyRequests
		}
		if response.Code != want {
			t.Fatalf("attempt %d status = %d, want %d", attempt, response.Code, want)
		}
	}
	connector.mu.Lock()
	defer connector.mu.Unlock()
	if connector.attempts != loginFailureLimit {
		t.Fatalf("recorded failed attempts = %d, want %d", connector.attempts, loginFailureLimit)
	}
	if len(connector.emailKey) != sha256.Size ||
		string(connector.emailKey) == "missing@example.com" {
		t.Fatal("login throttle did not persist a SHA-256 email key")
	}
}

type adminReportConnector struct {
	appointmentQuery string
	appointmentArgs  []driver.NamedValue
}

func (connector *adminReportConnector) Connect(context.Context) (driver.Conn, error) {
	return adminReportConn{connector: connector}, nil
}

func (connector *adminReportConnector) Driver() driver.Driver {
	return adminReportDriver{connector: connector}
}

type adminReportDriver struct {
	connector *adminReportConnector
}

func (reportDriver adminReportDriver) Open(string) (driver.Conn, error) {
	return reportDriver.connector.Connect(context.Background())
}

type adminReportConn struct {
	connector *adminReportConnector
}

func (adminReportConn) Prepare(string) (driver.Stmt, error) {
	return nil, errors.New("not implemented")
}

func (adminReportConn) Close() error { return nil }

func (adminReportConn) Begin() (driver.Tx, error) {
	return nil, errors.New("not implemented")
}

func (connection adminReportConn) QueryContext(_ context.Context, query string, args []driver.NamedValue) (driver.Rows, error) {
	switch {
	case strings.Contains(query, "FROM call_requests"):
		return &adminReportRows{columns: []string{
			"id", "first_name", "last_name", "phone", "email", "care_type", "message", "status", "created_at",
		}}, nil
	case strings.Contains(query, "FROM public.appointment_requests ar"):
		connection.connector.appointmentQuery = query
		connection.connector.appointmentArgs = append([]driver.NamedValue(nil), args...)
		appointmentDate := time.Date(2026, time.November, 17, 0, 0, 0, 0, time.UTC)
		createdAt := appointmentDate.Add(-24 * time.Hour)
		updatedAt := appointmentDate.Add(time.Hour)
		return &adminReportRows{
			columns: []string{
				"id", "first_name", "last_name", "phone_country_iso2", "phone_country_code",
				"phone_number", "phone_e164", "email", "who_needs_care", "primary_service",
				"preferred_date", "preferred_time", "additional_notes", "status",
				"assigned_to_user_id", "assigned_to_name", "created_at", "updated_at",
			},
			values: [][]driver.Value{{
				int64(21), "Ada", "Lovelace", "GB", "+44", "7700900000", "+447700900000",
				"ada@example.com", "Mum", "Personal care", appointmentDate, "Morning",
				"Front door", "Confirmed", int64(9), "Sam Staff", createdAt, updatedAt,
			}},
		}, nil
	case strings.Contains(query, "FROM admin_activity"):
		return &adminReportRows{columns: []string{
			"id", "action", "request_id", "details", "created_at", "actor_user_id",
		}}, nil
	case strings.Contains(query, "FROM page_views_daily"):
		return &adminReportRows{columns: []string{"page_path", "views", "total_views"}}, nil
	default:
		return nil, errors.New("unexpected admin report query")
	}
}

type adminReportRows struct {
	columns []string
	values  [][]driver.Value
	next    int
}

func (rows *adminReportRows) Columns() []string { return rows.columns }
func (rows *adminReportRows) Close() error      { return nil }

func (rows *adminReportRows) Next(destination []driver.Value) error {
	if rows.next >= len(rows.values) {
		return io.EOF
	}
	copy(destination, rows.values[rows.next])
	rows.next++
	return nil
}
