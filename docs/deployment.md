# Local development and deployment

## Local development

For the full local dashboard, copy `.env.example` to `.env`, replace the three secret placeholders with separate random values, then run:

```powershell
docker compose up --build
```

Open the public site at <http://localhost:8080> and the private local dashboard at <http://localhost:8080/portal>. Enter `ADMIN_DEV_TOKEN` from `.env`. API and website host ports bind to `127.0.0.1`; use fake data only.

The local dashboard also offers staff/admin account sign-in. To test that flow, set `AUTH_ENCRYPTION_KEY` in `.env` to a base64-encoded random 32-byte value and rebuild the Go service. Local development still supports the admin-token sign-in. Staff invitation links are one-time and must be shared manually until an email provider is configured.

To run the frontend with Vite instead, start the Go, Python, and PostgreSQL services with Compose, then run `npm run dev` in `frontend`. Vite is available at <http://localhost:5173>; its API proxy forwards to the local Go and Python ports.

The Go service owns appointment requests, admin endpoints, and PostgreSQL writes. It calls the Python service on the private Compose network for aggregated traffic reports. The Python analytics route requires an internal token; interactive API documentation is disabled.

The administrator token is a **local development credential, not production authentication**. Keep `APP_ENV=development` and `VITE_ADMIN_AUTH_MODE=local` confined to local development. Production administrator access uses individual accounts, password plus mandatory TOTP MFA, one-time recovery codes, database-backed secure sessions, and admin/staff roles. Do not reuse `ADMIN_DEV_TOKEN` in a public deployment.

## AWS production deployment

Follow [AWS EC2 deployment](./aws-deployment.md). The AWS overlay runs the existing web, Go API, Python, and PostgreSQL containers on one EC2 host; Caddy terminates HTTPS. PostgreSQL data must use persistent encrypted EBS storage with tested backups. Only Caddy's ports 80 and 443 should be reachable from the internet; the application and database ports stay on the host or private Docker network.

The public appointment endpoint requires the server-only `INTAKE_PROXY_TOKEN`; the browser never receives it. New requests are saved as **Pending** and are not confirmed appointments. The endpoint applies a per-client-IP limit of 20 submissions per minute per API instance.

Care-related fields may contain sensitive personal data. Before accepting real requests, review the applicable privacy notice, lawful basis, retention/deletion, access controls, incident response, backup/restore, and healthcare obligations. Do not solicit detailed health information in free text.

Never place secrets in images, source control, frontend build variables, or browser storage. The default Compose setup is for local development; production uses the AWS overlay and a separate protected environment file.
