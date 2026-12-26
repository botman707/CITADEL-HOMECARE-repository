# Go API

The Go API is the primary application boundary. Its process entry point is `cmd/api`; route handling lives in `internal/httpapi`. It owns appointment-request storage, legacy call-request storage, aggregate page-view writes, and the protected admin overview, request-status, and reporting routes. Appointment submissions are validated and saved in PostgreSQL through `POST /appointments`, start in `Pending`, and remain separate from confirmed appointments until an authorized staff member updates their status. The API applies the appointment schema migration at startup.

```powershell
go test ./...
```

Run the complete stack with Docker Compose from the repository root. The Go service requires `DATABASE_URL`. With `APP_ENV=development`, legacy admin bearer-token access continues to use `ADMIN_DEV_TOKEN`; keep it a long random secret and use it only locally. With `APP_ENV=production`, admin routes use database-backed sessions and mandatory TOTP MFA, independently of `ADMIN_DEV_TOKEN`. Production startup requires `AUTH_ENCRYPTION_KEY`, the base64 encoding of 32 cryptographically random bytes, to encrypt stored TOTP secrets.

Create the initial account once, before any other user exists, from the Go API module directory:

```powershell
go run ./cmd/api admin create-user --email admin@example.com --role admin
```

Use `--role staff` to bootstrap a staff account instead. The command runs the auth schema migration, creates the account with a random initial password, and prints that password once; securely deliver it to the user. Initial login requires TOTP enrollment. Subsequent accounts are created through the admin-only `POST /auth/users` API, which returns a one-time invitation token for the user to set their own password. Administrators can issue a new invitation or password-setup link with `POST /auth/users/{id}/invitation`; these links expire after 72 hours and revoke the user's existing sessions. The API applies its schema migrations at process startup.

The role-aware staff and administration portal refreshes service and request monitoring every 30 seconds. Staff see only bookings assigned to their account; administrators can review all bookings, manage staff, assign and reassign requests, and access reports. New appointment requests remain `Pending` until reviewed and assigned. `GET /admin/report?from=YYYY-MM-DD&to=YYYY-MM-DD` returns legacy call-request totals, aggregate page views, matching call requests, and activity for an inclusive date range of up to 366 days. Report exports contain contact information and should be handled as private data.
