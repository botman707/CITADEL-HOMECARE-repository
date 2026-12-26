# Architecture and project structure

## Service boundaries

```text
Browser
  └── Nginx / Vite dev proxy
      ├── /                 React website
      ├── /api/*            Go API (public intake, private admin)
      └── Go API ────────── Python service (private aggregate analytics)
          └─────────────── PostgreSQL
```

The React app includes a route at `/portal` that is not linked from the public navigation. The Go API owns call-request storage and authenticated admin endpoints. The Python service computes page-view summaries from aggregated PostgreSQL rows and is called only by Go for this function. Local development admin access uses a bearer token held in component memory. Production admin access uses individual accounts, password plus mandatory TOTP MFA, one-time recovery codes, secure database-backed sessions, and administrator/staff roles. The public intake and page-view write endpoints remain disabled outside local development.

The local Compose stack uses PostgreSQL for call requests, daily page totals, and admin audit events. Traffic counts do not include cookies, visitor profiles, or saved IP addresses. Treat call-request data as sensitive: use fake data locally, and do not collect health information through the form.

## Frontend: `frontend/src`

The current website is rendered by `App.tsx`, with global styles in `index.css`, page styles in `App.css`, and external-service integrations under `services/`. Use the existing `app/` directory for startup, route selection, and providers. As page functionality grows, organize additions by responsibility:

```text
src/
├── app/                 # Application bootstrap, routing, and providers
├── assets/              # Images, fonts, and static imports
├── components/          # Shared navigation, footer, and presentation UI
├── features/
│   ├── appointments/    # Appointment-specific form and behavior
│   └── care/            # Care-service content and interactions
├── pages/               # Route-level page composition
├── services/            # Typed clients for backend APIs
├── styles/              # Shared tokens and global styles
└── types/               # Shared frontend contracts
```

Prefer feature-local components for UI that is not shared. Keep API calls in services rather than embedding network requests in presentational components. Do not place authentication, health information, or appointment records in browser storage.

## Go API: `backend/go-api`

```text
cmd/api/                 # Executable entry point and process lifecycle
internal/httpapi/        # HTTP routes, handlers, and transport tests
```

Keep internal implementation packages under `internal/`; add domain packages only when a real use case requires them. The API uses PostgreSQL through `database/sql` and pgx. Its local-only routes accept call requests, record daily page totals, and protect admin overview/status operations with a development token. Production SSO/MFA is not configured yet.

## Python service: `backend/python-service`

```text
app/
├── api/
│   ├── routes/          # HTTP endpoints
│   └── router.py        # Route assembly
├── core/                # Runtime configuration and shared concerns
├── db/                  # Database engine, sessions, and metadata
├── models/              # Persistence models
├── schemas/              # Request and response contracts
└── services/             # Application/business logic
tests/                    # Service-level tests
```

The internal analytics route returns aggregate page totals to the Go API and requires `INTERNAL_ANALYTICS_TOKEN`. Interactive docs are disabled. Keep this service private in deployment; it is not an authentication or appointment API.

## Data and infrastructure

`database/init/001_admin_dashboard.sql` initializes the local PostgreSQL volume on first creation. It is a local bootstrap, not a production migration/rollback system. `infrastructure/docker/` contains one image definition per service. `infrastructure/nginx/` serves the single-page website and forwards API paths. `compose.yaml` is for local development, binds host ports to loopback, and is not a production deployment definition.
