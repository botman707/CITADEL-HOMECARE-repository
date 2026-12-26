# Citadel Homecare

Citadel Homecare is a responsive home-care website with a React/TypeScript frontend, a Go API, a Python analytics service, and PostgreSQL storage for local development.

## Project layout

```text
.
├── backend/
│   ├── go-api/                 # Go HTTP API (cmd + internal packages)
│   └── python-service/         # FastAPI service (app + tests)
├── database/                   # Database and migration conventions
├── docs/                       # Architecture, API, and deployment guides
├── frontend/                   # React + TypeScript + Vite website
├── infrastructure/
│   ├── docker/                 # Service container build definitions
│   └── nginx/                  # Frontend hosting and API proxy
├── tests/                      # Cross-service test guidance
├── compose.yaml                # Local container stack
├── compose.aws.yaml            # AWS EC2 production overlay
├── Makefile                    # Common development commands (GNU Make)
└── .env.example                # Environment variable template
```

More detailed frontend and backend boundaries are documented in [docs/architecture.md](docs/architecture.md).

## Quick start: website only

Requirements: Node.js 22.12+ and npm.

```powershell
cd frontend
npm ci
npm run dev
```

Open the local URL printed by Vite, usually <http://localhost:5173>.

## Run the full container stack

Requirements: Docker with the Compose plugin.

1. Copy `.env.example` to `.env`.
2. Replace the three `replace-with-...` values with separate random hexadecimal secrets. Generate one in PowerShell with:

   ```powershell
   $rng = [System.Security.Cryptography.RandomNumberGenerator]::Create()
   $bytes = New-Object byte[] 32
   $rng.GetBytes($bytes)
   [Convert]::ToHexString($bytes)
   ```

   Run it separately for `POSTGRES_PASSWORD`, `ADMIN_DEV_TOKEN`, and `INTERNAL_ANALYTICS_TOKEN`. Never commit `.env`.
3. Start the local stack:

   ```powershell
   docker compose up --build
   ```

4. Open <http://localhost:8080> for the website or <http://localhost:8080/portal> for the dashboard. Sign in with an invited staff or administrator account by default; after the password is accepted, complete the authenticator setup or enter your MFA code. The local admin token is a separate development-only option on the sign-in page and uses the `ADMIN_DEV_TOKEN` value from `.env`. Set `AUTH_ENCRYPTION_KEY` in `.env` to test account sign-in with MFA.

The dashboard displays stored call requests, service health, aggregate public page views, and an admin activity audit trail that includes visits to admin sections. Dashboard, bookings, staff-directory, and generated-report data refresh every 30 seconds. Go owns call-request storage and protected admin endpoints; it calls the private Python service for aggregated traffic reports. API and website ports bind to the local machine only. Local form submissions are stored in the Compose PostgreSQL volume; use test data only. Production administrator access uses individual accounts, password plus TOTP MFA, recovery codes, and role-based sessions. Cloud deployment and data-handling controls still need to be configured before accepting real enquiries. FastAPI interactive documentation is disabled.

AWS EC2 deployment instructions for the production Docker Compose stack are in [docs/aws-deployment.md](docs/aws-deployment.md). Do not deploy real patient data without separately reviewing privacy, legal, security, and operational requirements.

## Development commands

Run `make help` to list the available commands if GNU Make is installed. On Windows without Make, use the package/service commands directly:

```powershell
Set-Location frontend
npm run dev
npm run build
npm run lint
```

```powershell
Set-Location backend/go-api
go test ./...
```

```powershell
Set-Location backend/python-service
python -m venv .venv
.\.venv\Scripts\Activate.ps1
python -m pip install -r requirements-dev.txt
python -m pytest
```

## Configuration

Start from [.env.example](.env.example). Do not commit `.env`, credentials, patient information, or other sensitive data. See [docs/deployment.md](docs/deployment.md) before deploying.



<!-- 

Set-Location 'C:\Users\User\Pictures\CITADEL-HOMECARE\backend\python-service'
python -m venv .venv
.\.venv\Scripts\Activate.ps1
python -m pip install -r requirements.txt
python -m uvicorn app.main:app --reload -->