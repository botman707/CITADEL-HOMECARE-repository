# API development guide

## Local endpoints

| Service | Direct URL | Health endpoint | Interactive documentation |
| --- | --- | --- | --- |
| Go API | `http://localhost:8081` | `GET /healthz` | Not configured |
| Python service | `http://localhost:8000` | `GET /healthz` | Disabled |
| Website proxy | `http://localhost:5173` (Vite) or `http://localhost:8080` (Compose) | `/api/healthz` | — |

The Vite development server and Nginx proxy `/api/` to Go. The Python service is not proxied to the browser; Go calls its internal analytics route over the Compose network.

## Current contracts

`GET /healthz` returns HTTP 200 and a small service identity response:

```json
{
  "status": "ok",
  "service": "go-api"
}
```

The Python service returns the same shape with `"service": "python-service"`. These endpoints are for liveness checks only, not readiness checks against external dependencies.

## Local development routes

| Method and route | Purpose | Access |
| --- | --- | --- |
| `POST /appointments` | Save an appointment request in PostgreSQL with `Pending` status | Public form via the website proxy; production requires the server-only `INTAKE_PROXY_TOKEN` |
| `POST /analytics/pageview` | Increment an aggregate daily page total | Local development only; allowlisted paths, no IP/cookie storage |
| `POST /auth/login` | Verify an account password and begin MFA | Production; returns a short-lived MFA or MFA-enrollment challenge |
| `POST /auth/verify` | Verify a TOTP or one-time recovery code | Production; sets the secure session cookie and returns a CSRF token |
| `GET /auth/session` | Restore the current administrator/staff account | Production; authenticated session |
| `POST /auth/logout` | Revoke the current session | Production; authenticated session and CSRF token |
| `PATCH /auth/profile` | Update the signed-in user's name, title, and department | Authenticated staff/admin session and CSRF token |
| `GET /auth/users` | List staff and administrator accounts | Administrator role |
| `POST /auth/users` | Create an account and issue a one-time password setup invitation | Administrator role and CSRF token |
| `PATCH /auth/users/{id}` | Edit staff profile, role, availability, or account status | Administrator role and CSRF token |
| `POST /auth/users/{id}/invitation` | Issue/reissue a one-time invitation or password setup link | Administrator role and CSRF token |
| `POST /auth/users/{id}/reset-password` | Compatibility alias that issues a password setup link | Administrator role and CSRF token |
| `POST /auth/invitations/accept` | Set a password with a one-use, expiring token | Public link token; password must be at least 12 characters |
| `GET /admin/overview` | Read role-scoped bookings, service health, aggregate traffic, and activity | Development bearer token locally; production administrator/staff session |
| `GET /admin/report` | Generate a bounded date-range report of legacy call enquiries and aggregate traffic | Administrator role |
| `PATCH /admin/appointment-requests/{id}/assignment` | Assign or unassign a booking and record audit activity | Administrator role and CSRF token |
| `PATCH /admin/appointment-requests/{id}/status` | Change a booking status; staff may update only assigned bookings and allowed workflow transitions | Authenticated staff/admin session; CSRF token for session requests |
| `PATCH /admin/call-requests/{id}/status` | Update a legacy call enquiry and write an audit event | Administrator role; CSRF token in production |
| `GET /internal/analytics/summary` | Return aggregated traffic to Go | Python internal key required; never expose to browsers |

`APP_ENV=development` retains the local bearer-token workflow and also supports account sessions for staff-flow testing. Set `AUTH_ENCRYPTION_KEY` to a base64-encoded random 32-byte value to test MFA locally. In production, the Go API requires password plus TOTP enrollment/verification, issues database-backed secure sessions, and uses admin/staff roles. TOTP secrets are encrypted at rest using the required server-side `AUTH_ENCRYPTION_KEY`; recovery codes are single-use. Set the frontend build variable `VITE_ADMIN_AUTH_MODE=totp` for production. Never expose the encryption key, database credentials, or intake-proxy token to the frontend. The public form uses the website's HTTPS origin and a server-to-server proxy token; it does not use a browser JWT.

Administrators issue single-use account invitation/password setup links that expire after 72 hours. Since no email provider is configured, the admin workspace displays each link once for secure manual sharing. Staff can view only their assigned bookings. New requests remain `Pending` until reviewed and assigned; staff can accept or decline an assignment, and declining returns the request to the unassigned `Pending` queue. Further allowed staff updates are `Confirmed`, `Rescheduled`, and `Completed`.

## Adding an endpoint

1. Agree on request/response fields and validation before implementing the handler.
2. Keep transport parsing and status codes in the route/handler layer.
3. Put business behavior behind the route in a service/use-case layer.
4. Add tests for valid requests, invalid input, and relevant error cases.
5. Update this document when a public contract changes.

Do not solicit detailed medical or clinical information in the public form. Care-related enquiry fields may still be sensitive personal data; define the applicable lawful basis, privacy notice, retention/deletion, access controls, incident response, and compliance requirements before accepting real enquiries.
