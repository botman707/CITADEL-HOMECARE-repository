package httpapi

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	_ "embed"
	"encoding/base32"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"net/http"
	"net/mail"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"golang.org/x/crypto/bcrypt"
)

const (
	sessionCookieName  = "citadel_session"
	sessionLifetime    = 12 * time.Hour
	challengeLifetime  = 5 * time.Minute
	invitationLifetime = 72 * time.Hour
	maxAuthAttempts    = 5
	loginFailureLimit  = 5
	loginFailureWindow = 15 * time.Minute
)

var ErrInvalidEncryptionKey = errors.New("TOTP encryption key must be exactly 32 bytes")

type authUser struct {
	ID            int64     `json:"id"`
	Email         string    `json:"email"`
	Role          string    `json:"role"`
	Active        bool      `json:"active"`
	FirstName     string    `json:"firstName"`
	LastName      string    `json:"lastName"`
	JobTitle      string    `json:"jobTitle"`
	Department    string    `json:"department"`
	Availability  string    `json:"availability"`
	SetupComplete bool      `json:"setupComplete"`
	CreatedAt     time.Time `json:"createdAt"`
}

type authIdentity struct {
	ID         int64  `json:"id"`
	Email      string `json:"email"`
	Role       string `json:"role"`
	FirstName  string `json:"firstName"`
	LastName   string `json:"lastName"`
	JobTitle   string `json:"jobTitle"`
	Department string `json:"department"`
}

type authChallenge struct {
	UserID          int64
	Purpose         string
	EncryptedSecret []byte
}

type sessionIdentityKey struct{}

// AuthSchemaMigration provisions database-backed authentication on API startup.
//
//go:embed migrations/001_auth.sql
var AuthSchemaMigration string

// DashboardSchemaMigration provisions API-owned tables on non-Compose databases.
//
//go:embed migrations/000_admin_dashboard.sql
var DashboardSchemaMigration string

// AppointmentRequestsSchemaMigration provisions appointment submissions.
//
//go:embed migrations/002_appointment_requests.sql
var AppointmentRequestsSchemaMigration string

// StaffPortalSchemaMigration adds staff profiles, booking assignments, and invitations.
//
//go:embed migrations/003_staff_portal.sql
var StaffPortalSchemaMigration string

func schemaMigrationSequence() []string {
	return []string{DashboardSchemaMigration, AuthSchemaMigration, AppointmentRequestsSchemaMigration, StaffPortalSchemaMigration}
}

func MigrateSchema(ctx context.Context, db *sql.DB) error {
	if db == nil {
		return errors.New("database is required for schema migrations")
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, migration := range schemaMigrationSequence() {
		for _, statement := range strings.Split(migration, ";") {
			if strings.TrimSpace(statement) == "" {
				continue
			}
			if _, err := tx.ExecContext(ctx, statement); err != nil {
				return err
			}
		}
	}
	return tx.Commit()
}

// ParseTOTPEncryptionKey accepts 32 random bytes encoded as base64.
func ParseTOTPEncryptionKey(value string) ([]byte, error) {
	value = strings.TrimSpace(value)
	key, err := base64.StdEncoding.DecodeString(value)
	if err != nil {
		key, err = base64.RawStdEncoding.DecodeString(value)
	}
	if err != nil || len(key) != 32 {
		return nil, ErrInvalidEncryptionKey
	}
	return key, nil
}

func (s *server) authLogin(w http.ResponseWriter, r *http.Request) {
	if s.config.DB == nil {
		http.Error(w, "authentication is unavailable", http.StatusServiceUnavailable)
		return
	}
	if s.config.Environment == "production" && len(s.config.TOTPEncryptionKey) != 32 {
		http.Error(w, "authentication is not configured", http.StatusServiceUnavailable)
		return
	}
	var input struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if err := decodeJSON(w, r, &input, 4096); err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}
	input.Email = normalizeEmail(input.Email)
	if !validAuthEmail(input.Email) || len(input.Password) == 0 || len(input.Password) > 1024 {
		http.Error(w, "invalid email or password", http.StatusUnauthorized)
		return
	}
	emailHash := hashNormalizedEmail(input.Email)
	blocked, err := s.loginBlocked(r.Context(), emailHash)
	if err != nil {
		http.Error(w, "authentication is unavailable", http.StatusServiceUnavailable)
		return
	}
	if blocked {
		http.Error(w, "too many failed login attempts; try again later", http.StatusTooManyRequests)
		return
	}

	var userID int64
	var passwordHash []byte
	var active, totpEnabled, setupComplete bool
	err = s.config.DB.QueryRowContext(r.Context(), `
		SELECT id, password_hash, active, totp_enabled, setup_complete
		FROM auth_users WHERE email = $1
	`, input.Email).Scan(&userID, &passwordHash, &active, &totpEnabled, &setupComplete)
	if errors.Is(err, sql.ErrNoRows) {
		// Keep unknown-account failures close to the bcrypt cost of valid accounts.
		if compareErr := bcrypt.CompareHashAndPassword(dummyPasswordHash, []byte(input.Password)); compareErr != nil &&
			!errors.Is(compareErr, bcrypt.ErrMismatchedHashAndPassword) {
			http.Error(w, "authentication is unavailable", http.StatusServiceUnavailable)
			return
		}
		s.failedLoginResponse(w, r, emailHash)
		return
	}
	if err != nil {
		http.Error(w, "authentication is unavailable", http.StatusServiceUnavailable)
		return
	}
	if !active || !setupComplete || bcrypt.CompareHashAndPassword(passwordHash, []byte(input.Password)) != nil {
		s.failedLoginResponse(w, r, emailHash)
		return
	}
	if _, err := s.config.DB.ExecContext(r.Context(), `
		DELETE FROM auth_login_attempts WHERE email_hash = $1
	`, emailHash); err != nil {
		http.Error(w, "authentication is unavailable", http.StatusServiceUnavailable)
		return
	}

	purpose := "mfa"
	var encryptedSecret []byte
	var plaintextSecret []byte
	if !totpEnabled {
		purpose = "enroll"
		var encryptErr error
		plaintextSecret, encryptErr = randomBytes(20)
		if encryptErr != nil {
			http.Error(w, "authentication is unavailable", http.StatusServiceUnavailable)
			return
		}
		encryptedSecret, encryptErr = encryptTOTPSecret(s.config.TOTPEncryptionKey, plaintextSecret)
		if encryptErr != nil {
			http.Error(w, "authentication is unavailable", http.StatusServiceUnavailable)
			return
		}
	}
	token, tokenHash, err := newOpaqueToken()
	if err != nil {
		http.Error(w, "authentication is unavailable", http.StatusServiceUnavailable)
		return
	}
	tx, err := s.config.DB.BeginTx(r.Context(), nil)
	if err != nil {
		http.Error(w, "authentication is unavailable", http.StatusServiceUnavailable)
		return
	}
	defer tx.Rollback()
	var lockedUserID int64
	if err := tx.QueryRowContext(r.Context(), `
		SELECT id FROM auth_users WHERE id = $1 AND active = TRUE FOR UPDATE
	`, userID).Scan(&lockedUserID); err != nil {
		http.Error(w, "invalid email or password", http.StatusUnauthorized)
		return
	}
	if _, err := tx.ExecContext(r.Context(), `DELETE FROM auth_challenges WHERE user_id = $1`, userID); err != nil {
		http.Error(w, "authentication is unavailable", http.StatusServiceUnavailable)
		return
	}
	_, err = tx.ExecContext(r.Context(), `
		INSERT INTO auth_challenges (token_hash, user_id, purpose, encrypted_secret, expires_at)
		VALUES ($1, $2, $3, $4, $5)
	`, tokenHash, userID, purpose, nullableBytes(encryptedSecret), time.Now().UTC().Add(challengeLifetime))
	if err != nil {
		http.Error(w, "authentication is unavailable", http.StatusServiceUnavailable)
		return
	}
	if err := tx.Commit(); err != nil {
		http.Error(w, "authentication is unavailable", http.StatusServiceUnavailable)
		return
	}
	response := map[string]any{"step": purpose, "challengeToken": token}
	if purpose == "enroll" {
		response["secret"] = base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(plaintextSecret)
		label := url.PathEscape("Citadel Homecare:" + input.Email)
		query := url.Values{"secret": {response["secret"].(string)}, "issuer": {"Citadel Homecare"}, "algorithm": {"SHA1"}, "digits": {"6"}, "period": {"30"}}
		response["otpauthUrl"] = "otpauth://totp/" + label + "?" + query.Encode()
	}
	writeJSON(w, http.StatusOK, response)
}

func (s *server) authVerify(w http.ResponseWriter, r *http.Request) {
	if s.config.DB == nil {
		http.Error(w, "authentication is unavailable", http.StatusServiceUnavailable)
		return
	}
	var input struct {
		ChallengeToken string `json:"challengeToken"`
		Code           string `json:"code"`
	}
	if err := decodeJSON(w, r, &input, 4096); err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}
	rawToken, err := base64.RawURLEncoding.DecodeString(input.ChallengeToken)
	if err != nil || len(rawToken) != 32 || len(input.Code) > 64 {
		http.Error(w, "invalid or expired authentication challenge", http.StatusUnauthorized)
		return
	}
	tokenHash := hashOpaqueToken(input.ChallengeToken)
	tx, err := s.config.DB.BeginTx(r.Context(), nil)
	if err != nil {
		http.Error(w, "authentication is unavailable", http.StatusServiceUnavailable)
		return
	}
	defer tx.Rollback()
	var challenge authChallenge
	err = tx.QueryRowContext(r.Context(), `
		SELECT user_id, purpose, encrypted_secret
		FROM auth_challenges
		WHERE token_hash = $1 AND expires_at > NOW() AND attempts < $2
		FOR UPDATE
	`, tokenHash[:], maxAuthAttempts).Scan(&challenge.UserID, &challenge.Purpose, &challenge.EncryptedSecret)
	if errors.Is(err, sql.ErrNoRows) {
		http.Error(w, "invalid or expired authentication challenge", http.StatusUnauthorized)
		return
	}
	if err != nil {
		http.Error(w, "authentication is unavailable", http.StatusServiceUnavailable)
		return
	}
	var identity authIdentity
	var active, enabled bool
	var storedSecret []byte
	var lastStep int64
	err = tx.QueryRowContext(r.Context(), `
		SELECT email, role, active, totp_enabled, totp_secret, last_totp_step,
			first_name, last_name, job_title, department
		FROM auth_users WHERE id = $1 FOR UPDATE
	`, challenge.UserID).Scan(
		&identity.Email, &identity.Role, &active, &enabled, &storedSecret,
		&lastStep, &identity.FirstName, &identity.LastName,
		&identity.JobTitle, &identity.Department,
	)
	if errors.Is(err, sql.ErrNoRows) || err == nil && !active {
		http.Error(w, "invalid or expired authentication challenge", http.StatusUnauthorized)
		return
	}
	if err != nil {
		http.Error(w, "authentication is unavailable", http.StatusServiceUnavailable)
		return
	}

	var secret []byte
	if challenge.Purpose == "enroll" {
		if enabled {
			http.Error(w, "invalid or expired authentication challenge", http.StatusUnauthorized)
			return
		}
		secret, err = decryptTOTPSecret(s.config.TOTPEncryptionKey, challenge.EncryptedSecret)
	} else {
		if !enabled || len(storedSecret) == 0 {
			http.Error(w, "invalid or expired authentication challenge", http.StatusUnauthorized)
			return
		}
		secret, err = decryptTOTPSecret(s.config.TOTPEncryptionKey, storedSecret)
	}
	if err != nil {
		http.Error(w, "authentication is unavailable", http.StatusServiceUnavailable)
		return
	}

	step, validCode := verifyTOTP(secret, input.Code, time.Now(), lastStep)
	var recoveryUsed bool
	if !validCode && challenge.Purpose == "mfa" {
		codeHash := sha256.Sum256([]byte(normalizeRecoveryCode(input.Code)))
		result, deleteErr := tx.ExecContext(r.Context(), `
			DELETE FROM auth_recovery_codes WHERE user_id = $1 AND code_hash = $2
		`, challenge.UserID, codeHash[:])
		if deleteErr != nil {
			http.Error(w, "authentication is unavailable", http.StatusServiceUnavailable)
			return
		}
		count, rowsErr := result.RowsAffected()
		if rowsErr != nil {
			http.Error(w, "authentication is unavailable", http.StatusServiceUnavailable)
			return
		}
		recoveryUsed = count == 1
	}
	if !validCode && !recoveryUsed {
		_, err = tx.ExecContext(r.Context(), `
			UPDATE auth_challenges SET attempts = attempts + 1 WHERE token_hash = $1
		`, tokenHash[:])
		if err != nil {
			http.Error(w, "authentication is unavailable", http.StatusServiceUnavailable)
			return
		}
		if err := tx.Commit(); err != nil {
			http.Error(w, "authentication is unavailable", http.StatusServiceUnavailable)
			return
		}
		http.Error(w, "invalid authentication code", http.StatusUnauthorized)
		return
	}

	var recoveryCodes []string
	if challenge.Purpose == "enroll" {
		recoveryCodes, err = saveRecoveryCodes(r.Context(), tx, challenge.UserID)
		if err != nil {
			http.Error(w, "authentication is unavailable", http.StatusServiceUnavailable)
			return
		}
		_, err = tx.ExecContext(r.Context(), `
			UPDATE auth_users SET totp_secret = $1, totp_enabled = TRUE, last_totp_step = $2
			WHERE id = $3
		`, challenge.EncryptedSecret, step, challenge.UserID)
		if err != nil {
			http.Error(w, "authentication is unavailable", http.StatusServiceUnavailable)
			return
		}
	} else if validCode {
		_, err = tx.ExecContext(r.Context(), `
			UPDATE auth_users SET last_totp_step = $1 WHERE id = $2
		`, step, challenge.UserID)
		if err != nil {
			http.Error(w, "authentication is unavailable", http.StatusServiceUnavailable)
			return
		}
	}
	if _, err = tx.ExecContext(r.Context(), `DELETE FROM auth_challenges WHERE token_hash = $1`, tokenHash[:]); err != nil {
		http.Error(w, "authentication is unavailable", http.StatusServiceUnavailable)
		return
	}
	sessionToken, sessionHash, err := newOpaqueToken()
	if err != nil {
		http.Error(w, "authentication is unavailable", http.StatusServiceUnavailable)
		return
	}
	csrfToken := deriveCSRFToken(sessionToken)
	csrfHash := hashOpaqueToken(csrfToken)
	expires := time.Now().UTC().Add(sessionLifetime)
	if _, err = tx.ExecContext(r.Context(), `
		INSERT INTO auth_sessions (token_hash, csrf_hash, user_id, expires_at)
		VALUES ($1, $2, $3, $4)
	`, sessionHash, csrfHash, challenge.UserID, expires); err != nil {
		http.Error(w, "authentication is unavailable", http.StatusServiceUnavailable)
		return
	}
	if err := tx.Commit(); err != nil {
		http.Error(w, "authentication is unavailable", http.StatusServiceUnavailable)
		return
	}
	s.setSessionCookie(w, sessionToken, expires)
	identity.ID = challenge.UserID
	response := map[string]any{
		"user":      identity,
		"csrfToken": csrfToken,
	}
	if challenge.Purpose == "enroll" {
		response["recoveryCodes"] = recoveryCodes
	}
	writeJSON(w, http.StatusOK, response)
}

func (s *server) authSession(w http.ResponseWriter, r *http.Request) {
	if !s.requireSession(w, r, false) {
		return
	}
	identity := r.Context().Value(sessionIdentityKey{}).(authIdentity)
	cookie, err := r.Cookie(sessionCookieName)
	if err != nil {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	csrfToken := deriveCSRFToken(cookie.Value)
	var storedHash []byte
	err = s.config.DB.QueryRowContext(r.Context(), `
		SELECT csrf_hash FROM auth_sessions
		WHERE token_hash = $1 AND expires_at > NOW()
	`, hashOpaqueToken(cookie.Value)).Scan(&storedHash)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
		} else {
			http.Error(w, "authentication is unavailable", http.StatusServiceUnavailable)
		}
		return
	}
	if !csrfTokenMatches(csrfToken, storedHash) {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"user": identity, "csrfToken": csrfToken})
}

func (s *server) authLogout(w http.ResponseWriter, r *http.Request) {
	if !s.requireSession(w, r, true) {
		return
	}
	cookie, err := r.Cookie(sessionCookieName)
	if err != nil {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	if _, err := s.config.DB.ExecContext(r.Context(), `
		DELETE FROM auth_sessions WHERE token_hash = $1
	`, hashOpaqueToken(cookie.Value)); err != nil {
		http.Error(w, "could not end session", http.StatusServiceUnavailable)
		return
	}
	s.clearSessionCookie(w)
	w.WriteHeader(http.StatusNoContent)
}

func (s *server) authUpdateProfile(w http.ResponseWriter, r *http.Request) {
	if !s.requireSession(w, r, true) {
		return
	}
	identity := r.Context().Value(sessionIdentityKey{}).(authIdentity)
	var input struct {
		FirstName  string `json:"firstName"`
		LastName   string `json:"lastName"`
		JobTitle   string `json:"jobTitle"`
		Department string `json:"department"`
	}
	if err := decodeJSON(w, r, &input, 4096); err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}
	input.FirstName = strings.TrimSpace(input.FirstName)
	input.LastName = strings.TrimSpace(input.LastName)
	input.JobTitle = strings.TrimSpace(input.JobTitle)
	input.Department = strings.TrimSpace(input.Department)
	if !validPersonName(input.FirstName) || !validPersonName(input.LastName) ||
		!validText(input.FirstName, 100) || !validText(input.LastName, 100) ||
		input.JobTitle == "" || !validText(input.JobTitle, 120) ||
		input.Department == "" || !validText(input.Department, 120) {
		http.Error(w, "valid name, job title, and department are required", http.StatusBadRequest)
		return
	}
	_, err := s.config.DB.ExecContext(r.Context(), `
		UPDATE auth_users SET first_name = $1, last_name = $2,
			job_title = $3, department = $4
		WHERE id = $5
	`, input.FirstName, input.LastName, input.JobTitle, input.Department, identity.ID)
	if err != nil {
		http.Error(w, "could not update profile", http.StatusServiceUnavailable)
		return
	}
	identity.FirstName = input.FirstName
	identity.LastName = input.LastName
	identity.JobTitle = input.JobTitle
	identity.Department = input.Department
	writeJSON(w, http.StatusOK, map[string]any{"user": identity})
}

func (s *server) adminUsers(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if s.config.DB == nil {
			http.Error(w, "authentication is unavailable", http.StatusServiceUnavailable)
			return
		}
		if s.config.Environment != "production" {
			if r.Header.Get("Authorization") != "" {
				if !s.devTokenConfigured() {
					http.Error(w, "local admin access is not configured", http.StatusServiceUnavailable)
					return
				}
				if !s.authorized(r) {
					w.Header().Set("WWW-Authenticate", "Bearer")
					http.Error(w, "unauthorized", http.StatusUnauthorized)
					return
				}
			} else if cookie, err := r.Cookie(sessionCookieName); err == nil && cookie.Value != "" {
				if !s.requireSession(w, r, r.Method != http.MethodGet && r.Method != http.MethodHead) {
					return
				}
			} else {
				if !s.devTokenConfigured() {
					http.Error(w, "local admin access is not configured", http.StatusServiceUnavailable)
					return
				}
				if !s.authorized(r) {
					w.Header().Set("WWW-Authenticate", "Bearer")
					http.Error(w, "unauthorized", http.StatusUnauthorized)
					return
				}
			}
			if identity, ok := r.Context().Value(sessionIdentityKey{}).(authIdentity); ok && !isAdminRole(identity.Role) {
				http.Error(w, "forbidden: administrator role required", http.StatusForbidden)
				return
			}
			next(w, r)
			return
		}
		if !s.requireSession(w, r, r.Method != http.MethodGet && r.Method != http.MethodHead) {
			return
		}
		identity := r.Context().Value(sessionIdentityKey{}).(authIdentity)
		if !isAdminRole(identity.Role) {
			http.Error(w, "forbidden: administrator role required", http.StatusForbidden)
			return
		}
		next(w, r)
	}
}

func (s *server) authListUsers(w http.ResponseWriter, r *http.Request) {
	rows, err := s.config.DB.QueryContext(r.Context(), `
		SELECT id, email, role, active, first_name, last_name, job_title,
			department, availability, setup_complete, created_at
		FROM auth_users ORDER BY created_at DESC, id DESC
	`)
	if err != nil {
		http.Error(w, "could not load users", http.StatusServiceUnavailable)
		return
	}
	defer rows.Close()
	users := make([]authUser, 0)
	for rows.Next() {
		var user authUser
		if err := rows.Scan(
			&user.ID, &user.Email, &user.Role, &user.Active,
			&user.FirstName, &user.LastName, &user.JobTitle,
			&user.Department, &user.Availability, &user.SetupComplete, &user.CreatedAt,
		); err != nil {
			http.Error(w, "could not load users", http.StatusServiceUnavailable)
			return
		}
		users = append(users, user)
	}
	if err := rows.Err(); err != nil {
		http.Error(w, "could not load users", http.StatusServiceUnavailable)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"users": users})
}

func (s *server) authCreateUser(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Email      string `json:"email"`
		Role       string `json:"role"`
		FirstName  string `json:"firstName"`
		LastName   string `json:"lastName"`
		JobTitle   string `json:"jobTitle"`
		Department string `json:"department"`
	}
	if err := decodeJSON(w, r, &input, 4096); err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}
	input.Email = normalizeEmail(input.Email)
	input.FirstName = strings.TrimSpace(input.FirstName)
	input.LastName = strings.TrimSpace(input.LastName)
	input.JobTitle = strings.TrimSpace(input.JobTitle)
	input.Department = strings.TrimSpace(input.Department)
	if !validAuthEmail(input.Email) || !validRole(input.Role) ||
		!validPersonName(input.FirstName) || !validPersonName(input.LastName) ||
		!validText(input.FirstName, 100) || !validText(input.LastName, 100) ||
		input.JobTitle == "" || !validText(input.JobTitle, 120) ||
		input.Department == "" || !validText(input.Department, 120) {
		http.Error(w, "valid name, email, job title, department, and role are required", http.StatusBadRequest)
		return
	}
	password, err := randomTemporaryPassword()
	if err != nil {
		http.Error(w, "could not create user", http.StatusServiceUnavailable)
		return
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		http.Error(w, "could not create user", http.StatusServiceUnavailable)
		return
	}
	tx, err := s.config.DB.BeginTx(r.Context(), nil)
	if err != nil {
		http.Error(w, "could not create user", http.StatusServiceUnavailable)
		return
	}
	defer tx.Rollback()
	var user authUser
	err = tx.QueryRowContext(r.Context(), `
		INSERT INTO auth_users (
			email, password_hash, role, first_name, last_name,
			job_title, department, setup_complete
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7, FALSE)
		RETURNING id, email, role, active, first_name, last_name,
			job_title, department, availability, setup_complete, created_at
	`, input.Email, hash, input.Role, input.FirstName, input.LastName,
		input.JobTitle, input.Department,
	).Scan(
		&user.ID, &user.Email, &user.Role, &user.Active, &user.FirstName,
		&user.LastName, &user.JobTitle, &user.Department, &user.Availability,
		&user.SetupComplete, &user.CreatedAt,
	)
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "unique") {
			http.Error(w, "email already exists", http.StatusConflict)
			return
		}
		http.Error(w, "could not create user", http.StatusServiceUnavailable)
		return
	}
	invitationToken, expiresAt, err := issueUserInvitation(r.Context(), tx, user.ID, adminActorID(r), "invite")
	if err != nil {
		http.Error(w, "could not create staff invitation", http.StatusServiceUnavailable)
		return
	}
	if _, err := tx.ExecContext(r.Context(), `
		INSERT INTO admin_activity (action, details, actor_user_id)
		VALUES ('user_created', $1, $2)
	`, fmt.Sprintf("user_id=%d role=%s", user.ID, user.Role), adminActorID(r)); err != nil {
		http.Error(w, "could not record user creation", http.StatusServiceUnavailable)
		return
	}
	if err := tx.Commit(); err != nil {
		http.Error(w, "could not create user", http.StatusServiceUnavailable)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"user": user, "invitationToken": invitationToken, "invitationExpiresAt": expiresAt,
	})
}

func (s *server) authUpdateUser(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		http.Error(w, "invalid user id", http.StatusBadRequest)
		return
	}
	var input struct {
		Active       *bool   `json:"active"`
		Role         *string `json:"role"`
		FirstName    *string `json:"firstName"`
		LastName     *string `json:"lastName"`
		JobTitle     *string `json:"jobTitle"`
		Department   *string `json:"department"`
		Availability *string `json:"availability"`
	}
	if err := decodeJSON(w, r, &input, 4096); err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}
	if input.Active == nil && input.Role == nil && input.FirstName == nil &&
		input.LastName == nil && input.JobTitle == nil && input.Department == nil &&
		input.Availability == nil {
		http.Error(w, "at least one user field must be provided", http.StatusBadRequest)
		return
	}
	tx, err := s.config.DB.BeginTx(r.Context(), nil)
	if err != nil {
		http.Error(w, "could not update user", http.StatusServiceUnavailable)
		return
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(r.Context(), `SELECT pg_advisory_xact_lock($1)`, int64(728194603)); err != nil {
		http.Error(w, "could not update user", http.StatusServiceUnavailable)
		return
	}
	var previous authUser
	err = tx.QueryRowContext(r.Context(), `
		SELECT id, email, role, active, first_name, last_name,
			job_title, department, availability, setup_complete, created_at
		FROM auth_users WHERE id = $1 FOR UPDATE
	`, id).Scan(
		&previous.ID, &previous.Email, &previous.Role, &previous.Active,
		&previous.FirstName, &previous.LastName, &previous.JobTitle,
		&previous.Department, &previous.Availability, &previous.SetupComplete, &previous.CreatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		http.Error(w, "user not found", http.StatusNotFound)
		return
	}
	if err != nil {
		http.Error(w, "could not update user", http.StatusServiceUnavailable)
		return
	}
	user := previous
	if input.Active != nil {
		user.Active = *input.Active
	}
	if input.Role != nil {
		if !validRole(*input.Role) {
			http.Error(w, "invalid role", http.StatusBadRequest)
			return
		}
		user.Role = *input.Role
	}
	if input.FirstName != nil {
		user.FirstName = strings.TrimSpace(*input.FirstName)
	}
	if input.LastName != nil {
		user.LastName = strings.TrimSpace(*input.LastName)
	}
	if input.JobTitle != nil {
		user.JobTitle = strings.TrimSpace(*input.JobTitle)
	}
	if input.Department != nil {
		user.Department = strings.TrimSpace(*input.Department)
	}
	if input.Availability != nil {
		user.Availability = strings.TrimSpace(*input.Availability)
	}
	if user.Availability != "active" && user.Availability != "on_leave" {
		http.Error(w, "availability must be active or on_leave", http.StatusBadRequest)
		return
	}
	profileChanged := input.FirstName != nil || input.LastName != nil ||
		input.JobTitle != nil || input.Department != nil
	if profileChanged && (!validPersonName(user.FirstName) || !validPersonName(user.LastName) ||
		!validText(user.FirstName, 100) || !validText(user.LastName, 100) ||
		user.JobTitle == "" || !validText(user.JobTitle, 120) ||
		user.Department == "" || !validText(user.Department, 120)) {
		http.Error(w, "valid name, job title, and department are required", http.StatusBadRequest)
		return
	}
	if previous.Role == "admin" && previous.Active &&
		(!user.Active || user.Role != "admin") {
		var activeAdmins int
		if err := tx.QueryRowContext(r.Context(), `
			SELECT COUNT(*) FROM auth_users WHERE role = 'admin' AND active = TRUE
		`).Scan(&activeAdmins); err != nil {
			http.Error(w, "could not update user", http.StatusServiceUnavailable)
			return
		}
		if !mayDeactivateLastAdmin(true, activeAdmins) {
			http.Error(w, "cannot deactivate the last active administrator", http.StatusConflict)
			return
		}
	}
	err = tx.QueryRowContext(r.Context(), `
		UPDATE auth_users SET
			active = $1, role = $2, first_name = $3, last_name = $4,
			job_title = $5, department = $6, availability = $7
		WHERE id = $8
		RETURNING id, email, role, active, first_name, last_name,
			job_title, department, availability, setup_complete, created_at
	`, user.Active, user.Role, user.FirstName, user.LastName, user.JobTitle,
		user.Department, user.Availability, id,
	).Scan(
		&user.ID, &user.Email, &user.Role, &user.Active, &user.FirstName,
		&user.LastName, &user.JobTitle, &user.Department, &user.Availability,
		&user.SetupComplete, &user.CreatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		http.Error(w, "user not found", http.StatusNotFound)
		return
	}
	if err != nil {
		http.Error(w, "could not update user", http.StatusServiceUnavailable)
		return
	}
	if !user.Active || previous.Role != user.Role {
		if _, err := tx.ExecContext(r.Context(), `DELETE FROM auth_sessions WHERE user_id = $1`, id); err != nil {
			http.Error(w, "could not revoke user sessions", http.StatusServiceUnavailable)
			return
		}
	}
	if previous.Active != user.Active || previous.Role != user.Role ||
		previous.FirstName != user.FirstName || previous.LastName != user.LastName ||
		previous.JobTitle != user.JobTitle || previous.Department != user.Department ||
		previous.Availability != user.Availability {
		if _, err := tx.ExecContext(r.Context(), `
			INSERT INTO admin_activity (action, details, actor_user_id)
			VALUES ('user_updated', $1, $2)
		`, fmt.Sprintf("user_id=%d", user.ID), adminActorID(r)); err != nil {
			http.Error(w, "could not record user status change", http.StatusServiceUnavailable)
			return
		}
	}
	if err := tx.Commit(); err != nil {
		http.Error(w, "could not update user", http.StatusServiceUnavailable)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"user": user})
}

func (s *server) authResetPassword(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		http.Error(w, "invalid user id", http.StatusBadRequest)
		return
	}
	s.issuePasswordSetupLink(w, r, id, "password_reset")
}

func (s *server) authIssueInvitation(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		http.Error(w, "invalid user id", http.StatusBadRequest)
		return
	}
	var setupComplete bool
	if err := s.config.DB.QueryRowContext(r.Context(), `
		SELECT setup_complete FROM auth_users WHERE id = $1
	`, id).Scan(&setupComplete); errors.Is(err, sql.ErrNoRows) {
		http.Error(w, "user not found", http.StatusNotFound)
		return
	} else if err != nil {
		http.Error(w, "could not issue invitation", http.StatusServiceUnavailable)
		return
	}
	purpose := "invite"
	if setupComplete {
		purpose = "password_reset"
	}
	s.issuePasswordSetupLink(w, r, id, purpose)
}

func (s *server) issuePasswordSetupLink(w http.ResponseWriter, r *http.Request, userID int64, purpose string) {
	tx, err := s.config.DB.BeginTx(r.Context(), nil)
	if err != nil {
		http.Error(w, "could not issue password setup link", http.StatusServiceUnavailable)
		return
	}
	defer tx.Rollback()
	var exists int
	if err := tx.QueryRowContext(r.Context(), `SELECT 1 FROM auth_users WHERE id = $1 FOR UPDATE`, userID).Scan(&exists); errors.Is(err, sql.ErrNoRows) {
		http.Error(w, "user not found", http.StatusNotFound)
		return
	} else if err != nil {
		http.Error(w, "could not issue password setup link", http.StatusServiceUnavailable)
		return
	}
	token, expiresAt, err := issueUserInvitation(r.Context(), tx, userID, adminActorID(r), purpose)
	if err != nil {
		http.Error(w, "could not issue password setup link", http.StatusServiceUnavailable)
		return
	}
	if _, err := tx.ExecContext(r.Context(), `DELETE FROM auth_sessions WHERE user_id = $1`, userID); err != nil {
		http.Error(w, "could not revoke user sessions", http.StatusServiceUnavailable)
		return
	}
	if _, err := tx.ExecContext(r.Context(), `
		INSERT INTO admin_activity (action, details, actor_user_id)
		VALUES ($1, $2, $3)
	`, map[string]string{"invite": "user_invitation_issued", "password_reset": "user_password_setup_issued"}[purpose],
		fmt.Sprintf("user_id=%d", userID), adminActorID(r)); err != nil {
		http.Error(w, "could not record password setup link", http.StatusServiceUnavailable)
		return
	}
	if err := tx.Commit(); err != nil {
		http.Error(w, "could not issue password setup link", http.StatusServiceUnavailable)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"invitationToken": token, "expiresAt": expiresAt})
}

func (s *server) acceptUserInvitation(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Token    string `json:"token"`
		Password string `json:"password"`
	}
	if err := decodeJSON(w, r, &input, 4096); err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}
	rawToken, err := base64.RawURLEncoding.DecodeString(input.Token)
	if err != nil || len(rawToken) != 32 || !validSetupPassword(input.Password) {
		http.Error(w, "password setup link is invalid or password must be 12-72 characters", http.StatusBadRequest)
		return
	}
	passwordHash, err := bcrypt.GenerateFromPassword([]byte(input.Password), bcrypt.DefaultCost)
	if err != nil {
		http.Error(w, "could not set password", http.StatusServiceUnavailable)
		return
	}
	tx, err := s.config.DB.BeginTx(r.Context(), nil)
	if err != nil {
		http.Error(w, "could not set password", http.StatusServiceUnavailable)
		return
	}
	defer tx.Rollback()
	tokenHash := hashOpaqueToken(input.Token)
	var userID int64
	var purpose string
	err = tx.QueryRowContext(r.Context(), `
		SELECT user_id, purpose FROM auth_user_invitations
		WHERE token_hash = $1 AND consumed_at IS NULL AND expires_at > NOW()
		FOR UPDATE
	`, tokenHash).Scan(&userID, &purpose)
	if errors.Is(err, sql.ErrNoRows) {
		http.Error(w, "password setup link is invalid or expired", http.StatusGone)
		return
	}
	if err != nil {
		http.Error(w, "could not set password", http.StatusServiceUnavailable)
		return
	}
	if purpose == "invite" {
		_, err = tx.ExecContext(r.Context(), `
			UPDATE auth_users SET password_hash = $1, setup_complete = TRUE
			WHERE id = $2
		`, passwordHash, userID)
	} else {
		_, err = tx.ExecContext(r.Context(), `
			UPDATE auth_users SET password_hash = $1 WHERE id = $2
		`, passwordHash, userID)
	}
	if err != nil {
		http.Error(w, "could not set password", http.StatusServiceUnavailable)
		return
	}
	if _, err := tx.ExecContext(r.Context(), `
		UPDATE auth_user_invitations SET consumed_at = NOW() WHERE token_hash = $1
	`, tokenHash); err != nil {
		http.Error(w, "could not complete password setup", http.StatusServiceUnavailable)
		return
	}
	if _, err := tx.ExecContext(r.Context(), `
		INSERT INTO admin_activity (action, details, actor_user_id)
		VALUES ('user_password_set', $1, $2)
	`, fmt.Sprintf("user_id=%d", userID), nil); err != nil {
		http.Error(w, "could not record password setup", http.StatusServiceUnavailable)
		return
	}
	if err := tx.Commit(); err != nil {
		http.Error(w, "could not set password", http.StatusServiceUnavailable)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "password_set"})
}

func validSetupPassword(password string) bool {
	return utf8.RuneCountInString(password) >= 12 && len([]byte(password)) <= 72
}

func issueUserInvitation(ctx context.Context, tx *sql.Tx, userID int64, createdBy any, purpose string) (string, time.Time, error) {
	if purpose != "invite" && purpose != "password_reset" {
		return "", time.Time{}, errors.New("invalid password setup purpose")
	}
	token, tokenHash, err := newOpaqueToken()
	if err != nil {
		return "", time.Time{}, err
	}
	expiresAt := time.Now().UTC().Add(invitationLifetime)
	if _, err := tx.ExecContext(ctx, `
		DELETE FROM auth_user_invitations
		WHERE user_id = $1 AND consumed_at IS NULL
	`, userID); err != nil {
		return "", time.Time{}, err
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO auth_user_invitations (token_hash, user_id, purpose, created_by, expires_at)
		VALUES ($1, $2, $3, $4, $5)
	`, tokenHash, userID, purpose, createdBy, expiresAt); err != nil {
		return "", time.Time{}, err
	}
	return token, expiresAt, nil
}

func (s *server) requireSession(w http.ResponseWriter, r *http.Request, requireCSRF bool) bool {
	if s.config.DB == nil {
		http.Error(w, "authentication is unavailable", http.StatusServiceUnavailable)
		return false
	}
	cookie, err := r.Cookie(sessionCookieName)
	if err != nil || len(cookie.Value) == 0 {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return false
	}
	sessionHash := hashOpaqueToken(cookie.Value)
	var identity authIdentity
	var csrfHash []byte
	err = s.config.DB.QueryRowContext(r.Context(), `
		SELECT u.id, u.email, u.role, u.first_name, u.last_name,
			u.job_title, u.department, s.csrf_hash
		FROM auth_sessions s JOIN auth_users u ON u.id = s.user_id
		WHERE s.token_hash = $1 AND s.expires_at > NOW() AND u.active = TRUE
	`, sessionHash).Scan(
		&identity.ID, &identity.Email, &identity.Role, &identity.FirstName,
		&identity.LastName, &identity.JobTitle, &identity.Department, &csrfHash,
	)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
		} else {
			http.Error(w, "authentication is unavailable", http.StatusServiceUnavailable)
		}
		return false
	}
	expectedCSRF := deriveCSRFToken(cookie.Value)
	if !csrfTokenMatches(expectedCSRF, csrfHash) {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return false
	}
	if requireCSRF {
		provided := r.Header.Get("X-CSRF-Token")
		if subtle.ConstantTimeCompare([]byte(provided), []byte(expectedCSRF)) != 1 {
			http.Error(w, "forbidden: valid X-CSRF-Token required", http.StatusForbidden)
			return false
		}
	}
	*r = *r.WithContext(context.WithValue(r.Context(), sessionIdentityKey{}, identity))
	return true
}

func adminActorID(r *http.Request) any {
	identity, ok := r.Context().Value(sessionIdentityKey{}).(authIdentity)
	if !ok {
		return nil
	}
	return identity.ID
}

func (s *server) setSessionCookie(w http.ResponseWriter, token string, expires time.Time) {
	http.SetCookie(w, &http.Cookie{
		Name: sessionCookieName, Value: token, Path: "/", Expires: expires,
		MaxAge: int(time.Until(expires).Seconds()), HttpOnly: true,
		Secure: s.config.Environment == "production", SameSite: http.SameSiteStrictMode,
	})
}

func (s *server) clearSessionCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name: sessionCookieName, Value: "", Path: "/", MaxAge: -1,
		HttpOnly: true, Secure: s.config.Environment == "production",
		SameSite: http.SameSiteStrictMode,
	})
}

func normalizeEmail(value string) string {
	return strings.ToLower(strings.TrimSpace(value))
}

func validAuthEmail(value string) bool {
	if !validEmail(value) {
		return false
	}
	address, err := mail.ParseAddress(value)
	return err == nil && address.Address == value && !strings.ContainsAny(value, " ")
}

func validRole(role string) bool {
	return role == "admin" || role == "staff"
}

func mayDeactivateLastAdmin(targetIsActiveAdmin bool, activeAdminCount int) bool {
	return !targetIsActiveAdmin || activeAdminCount > 1
}

func isAdminRole(role string) bool {
	return role == "admin"
}

func csrfTokenMatches(provided string, expectedHash []byte) bool {
	if provided == "" || len(expectedHash) != sha256.Size {
		return false
	}
	providedHash := sha256.Sum256([]byte(provided))
	return subtle.ConstantTimeCompare(providedHash[:], expectedHash) == 1
}

func deriveCSRFToken(sessionToken string) string {
	sessionBytes, err := base64.RawURLEncoding.DecodeString(sessionToken)
	if err != nil || len(sessionBytes) != 32 {
		return ""
	}
	mac := hmac.New(sha256.New, sessionBytes)
	_, _ = mac.Write([]byte("citadel-homecare-csrf-v1"))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

func hashNormalizedEmail(email string) []byte {
	hash := sha256.Sum256([]byte(normalizeEmail(email)))
	return hash[:]
}

func (s *server) loginBlocked(ctx context.Context, emailHash []byte) (bool, error) {
	var blocked bool
	err := s.config.DB.QueryRowContext(ctx, `
		SELECT COALESCE(blocked_until > NOW(), FALSE)
		FROM auth_login_attempts WHERE email_hash = $1
	`, emailHash).Scan(&blocked)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	return blocked, err
}

func (s *server) failedLoginResponse(w http.ResponseWriter, r *http.Request, emailHash []byte) {
	blocked, err := s.recordFailedLogin(r.Context(), emailHash)
	if err != nil {
		http.Error(w, "authentication is unavailable", http.StatusServiceUnavailable)
		return
	}
	if blocked {
		http.Error(w, "too many failed login attempts; try again later", http.StatusTooManyRequests)
		return
	}
	http.Error(w, "invalid email or password", http.StatusUnauthorized)
}

func (s *server) recordFailedLogin(ctx context.Context, emailHash []byte) (bool, error) {
	var blocked bool
	err := s.config.DB.QueryRowContext(ctx, `
		INSERT INTO auth_login_attempts (email_hash, attempts, window_started_at, blocked_until)
		VALUES ($1, 1, NOW(), NULL)
		ON CONFLICT (email_hash) DO UPDATE SET
			attempts = CASE
				WHEN auth_login_attempts.window_started_at <= NOW() - INTERVAL '15 minutes' THEN 1
				ELSE auth_login_attempts.attempts + 1
			END,
			window_started_at = CASE
				WHEN auth_login_attempts.window_started_at <= NOW() - INTERVAL '15 minutes' THEN NOW()
				ELSE auth_login_attempts.window_started_at
			END,
			blocked_until = CASE
				WHEN auth_login_attempts.window_started_at <= NOW() - INTERVAL '15 minutes' THEN NULL
				WHEN auth_login_attempts.attempts + 1 >= $2 THEN NOW() + INTERVAL '15 minutes'
				ELSE auth_login_attempts.blocked_until
			END
		RETURNING COALESCE(blocked_until > NOW(), FALSE)
	`, emailHash, loginFailureLimit).Scan(&blocked)
	return blocked, err
}

func randomBytes(size int) ([]byte, error) {
	value := make([]byte, size)
	if _, err := rand.Read(value); err != nil {
		return nil, err
	}
	return value, nil
}

func newOpaqueToken() (string, []byte, error) {
	value, err := randomBytes(32)
	if err != nil {
		return "", nil, err
	}
	token := base64.RawURLEncoding.EncodeToString(value)
	return token, hashOpaqueToken(token), nil
}

func hashOpaqueToken(value string) []byte {
	hash := sha256.Sum256([]byte(value))
	return hash[:]
}

func nullableBytes(value []byte) any {
	if len(value) == 0 {
		return nil
	}
	return value
}

func encryptTOTPSecret(key, secret []byte) ([]byte, error) {
	if len(key) != 32 {
		return nil, ErrInvalidEncryptionKey
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	nonce, err := randomBytes(aead.NonceSize())
	if err != nil {
		return nil, err
	}
	return append(nonce, aead.Seal(nil, nonce, secret, nil)...), nil
}

func decryptTOTPSecret(key, ciphertext []byte) ([]byte, error) {
	if len(key) != 32 {
		return nil, ErrInvalidEncryptionKey
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	if len(ciphertext) < aead.NonceSize()+aead.Overhead() {
		return nil, errors.New("invalid encrypted TOTP secret")
	}
	return aead.Open(nil, ciphertext[:aead.NonceSize()], ciphertext[aead.NonceSize():], nil)
}

func totpCode(secret []byte, step int64) string {
	var counter [8]byte
	binary.BigEndian.PutUint64(counter[:], uint64(step))
	mac := hmac.New(sha1.New, secret)
	_, _ = mac.Write(counter[:])
	sum := mac.Sum(nil)
	offset := sum[len(sum)-1] & 0x0f
	value := binary.BigEndian.Uint32(sum[offset:offset+4]) & 0x7fffffff
	return fmt.Sprintf("%06d", value%1_000_000)
}

func verifyTOTP(secret []byte, code string, now time.Time, lastStep int64) (int64, bool) {
	if len(code) != 6 {
		return 0, false
	}
	for _, character := range code {
		if character < '0' || character > '9' {
			return 0, false
		}
	}
	current := now.Unix() / 30
	for step := current - 1; step <= current+1; step++ {
		if step <= lastStep {
			continue
		}
		expected := totpCode(secret, step)
		if subtle.ConstantTimeCompare([]byte(expected), []byte(code)) == 1 {
			return step, true
		}
	}
	return 0, false
}

func normalizeRecoveryCode(code string) string {
	return strings.ToUpper(strings.ReplaceAll(strings.TrimSpace(code), "-", ""))
}

func saveRecoveryCodes(ctx context.Context, tx *sql.Tx, userID int64) ([]string, error) {
	codes := make([]string, 10)
	for index := range codes {
		raw, err := randomBytes(10)
		if err != nil {
			return nil, err
		}
		code := strings.ToUpper(base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(raw))
		codes[index] = code[:5] + "-" + code[5:]
		hash := sha256.Sum256([]byte(normalizeRecoveryCode(codes[index])))
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO auth_recovery_codes (user_id, code_hash) VALUES ($1, $2)
		`, userID, hash[:]); err != nil {
			return nil, err
		}
	}
	return codes, nil
}

func randomTemporaryPassword() (string, error) {
	raw, err := randomBytes(24)
	if err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(raw), nil
}

// BootstrapUser creates an initially un-enrolled account for the CLI bootstrap
// command. Its password must be printed exactly once by the caller.
func BootstrapUser(ctx context.Context, db *sql.DB, email, role string) (authUser, string, error) {
	email = normalizeEmail(email)
	if !validAuthEmail(email) || !validRole(role) {
		return authUser{}, "", errors.New("valid email and role admin or staff are required")
	}
	password, err := randomTemporaryPassword()
	if err != nil {
		return authUser{}, "", err
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return authUser{}, "", err
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return authUser{}, "", err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(728194602)`); err != nil {
		return authUser{}, "", err
	}
	var exists bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM auth_users)`).Scan(&exists); err != nil {
		return authUser{}, "", err
	}
	if exists {
		return authUser{}, "", errors.New("bootstrap is only allowed before the first user exists")
	}
	var user authUser
	err = tx.QueryRowContext(ctx, `
		INSERT INTO auth_users (email, password_hash, role)
		VALUES ($1, $2, $3)
		RETURNING id, email, role, active, created_at
	`, email, hash, role).Scan(&user.ID, &user.Email, &user.Role, &user.Active, &user.CreatedAt)
	if err != nil {
		return authUser{}, "", err
	}
	if err := tx.Commit(); err != nil {
		return authUser{}, "", err
	}
	return user, password, nil
}

var dummyPasswordHash = []byte("$2a$10$N9qo8uLOickgx2ZMRZoMyeIjZAgcfl7p92ldGxad68LJZdL17lhWy")
