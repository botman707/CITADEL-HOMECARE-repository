# Python service

This FastAPI service provides internal aggregate page-view summaries to the Go API and exposes `GET /healthz`. It reads only aggregate data from PostgreSQL. The analytics route requires `INTERNAL_ANALYTICS_TOKEN`; keep the service on a private network. Interactive API documentation is disabled.

```powershell
python -m venv .venv
.\.venv\Scripts\Activate.ps1
python -m pip install -r requirements-dev.txt
python -m pytest
```

Use Docker Compose to run the service with its database and environment configuration. Do not expose the internal analytics route publicly or use the local development token in production.
