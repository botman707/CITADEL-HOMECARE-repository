CREATE TABLE IF NOT EXISTS call_requests (
    id BIGSERIAL PRIMARY KEY,
    first_name VARCHAR(80) NOT NULL,
    last_name VARCHAR(80) NOT NULL,
    phone VARCHAR(32) NOT NULL,
    email VARCHAR(254) NOT NULL,
    care_type VARCHAR(40) NOT NULL,
    message VARCHAR(500) NOT NULL DEFAULT '',
    status VARCHAR(20) NOT NULL DEFAULT 'new'
        CHECK (status IN ('new', 'contacted', 'closed')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS call_requests_created_at_idx
    ON call_requests (created_at DESC);
CREATE INDEX IF NOT EXISTS call_requests_status_idx
    ON call_requests (status);

CREATE TABLE IF NOT EXISTS page_views_daily (
    view_date DATE NOT NULL,
    page_path VARCHAR(120) NOT NULL,
    view_count BIGINT NOT NULL DEFAULT 0,
    PRIMARY KEY (view_date, page_path)
);

CREATE TABLE IF NOT EXISTS admin_activity (
    id BIGSERIAL PRIMARY KEY,
    action VARCHAR(80) NOT NULL,
    request_id BIGINT REFERENCES call_requests (id) ON DELETE SET NULL,
    details VARCHAR(120) NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS admin_activity_created_at_idx
    ON admin_activity (created_at DESC);
