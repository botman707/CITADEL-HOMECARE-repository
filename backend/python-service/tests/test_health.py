import asyncio

import httpx
from app.main import app


def test_health_check() -> None:
    async def get_health_response() -> httpx.Response:
        async with httpx.AsyncClient(
            transport=httpx.ASGITransport(app=app),
            base_url="http://testserver",
        ) as client:
            return await client.get("/healthz")

    response = asyncio.run(get_health_response())

    assert response.status_code == 200
    assert response.json() == {"status": "ok", "service": "python-service"}


def test_analytics_summary_requires_internal_key(monkeypatch) -> None:
    monkeypatch.setenv(
        "INTERNAL_ANALYTICS_TOKEN",
        "this-is-a-long-enough-internal-analytics-token",
    )
    monkeypatch.setenv("DATABASE_URL", "postgresql://unused")

    async def get_summary() -> httpx.Response:
        async with httpx.AsyncClient(
            transport=httpx.ASGITransport(app=app),
            base_url="http://testserver",
        ) as client:
            return await client.get(
                "/internal/analytics/summary",
                headers={"X-Internal-Analytics-Key": "wrong-key"},
            )

    response = asyncio.run(get_summary())
    assert response.status_code == 401


def test_interactive_api_docs_are_disabled() -> None:
    async def get_docs() -> httpx.Response:
        async with httpx.AsyncClient(
            transport=httpx.ASGITransport(app=app),
            base_url="http://testserver",
        ) as client:
            return await client.get("/docs")

    response = asyncio.run(get_docs())
    assert response.status_code == 404
