from fastapi import FastAPI

from app.api.router import api_router

app = FastAPI(
    title="Citadel Homecare Support API",
    description="A starter API for non-clinical home-care website services.",
    version="0.1.0",
    docs_url=None,
    redoc_url=None,
    openapi_url=None,
)
app.include_router(api_router)
