import hmac
import os
from datetime import date, timedelta

import psycopg
from fastapi import APIRouter, Header, HTTPException
from psycopg.rows import dict_row

router = APIRouter()


@router.get("/summary")
def analytics_summary(x_internal_analytics_key: str | None = Header(default=None)) -> dict:
    expected_key = os.getenv("INTERNAL_ANALYTICS_TOKEN", "")
    database_url = os.getenv("DATABASE_URL", "")
    if len(expected_key) < 32 or expected_key.startswith("replace-with-") or not database_url:
        raise HTTPException(status_code=503, detail="Analytics is not configured")
    if x_internal_analytics_key is None or not hmac.compare_digest(
        x_internal_analytics_key, expected_key
    ):
        raise HTTPException(status_code=401, detail="Unauthorized")

    start_date = date.today() - timedelta(days=29)
    try:
        with psycopg.connect(database_url, connect_timeout=3, row_factory=dict_row) as connection:
            total_views = connection.execute(
                """
                SELECT COALESCE(SUM(view_count), 0)::bigint AS total_views
                FROM page_views_daily
                WHERE view_date >= %s
                """,
                (start_date,),
            ).fetchone()["total_views"]
            rows = connection.execute(
                """
                SELECT page_path, SUM(view_count)::bigint AS views
                FROM page_views_daily
                WHERE view_date >= %s
                GROUP BY page_path
                ORDER BY views DESC, page_path ASC
                LIMIT 10
                """,
                (start_date,),
            ).fetchall()
    except psycopg.Error as error:
        raise HTTPException(status_code=503, detail="Analytics storage is unavailable") from error

    return {
        "period_days": 30,
        "total_views": total_views,
        "top_pages": rows,
    }
