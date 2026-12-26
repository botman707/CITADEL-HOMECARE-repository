ALTER TABLE auth_users
    ADD COLUMN IF NOT EXISTS first_name VARCHAR(100) NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS last_name VARCHAR(100) NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS job_title VARCHAR(120) NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS department VARCHAR(120) NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS availability TEXT NOT NULL DEFAULT 'active',
    ADD COLUMN IF NOT EXISTS setup_complete BOOLEAN NOT NULL DEFAULT TRUE;

ALTER TABLE auth_users
    DROP CONSTRAINT IF EXISTS auth_users_availability_check;

ALTER TABLE auth_users
    ADD CONSTRAINT auth_users_availability_check
        CHECK (availability IN ('active', 'on_leave'));

CREATE TABLE IF NOT EXISTS auth_user_invitations (
    token_hash BYTEA PRIMARY KEY,
    user_id BIGINT NOT NULL REFERENCES auth_users(id) ON DELETE CASCADE,
    purpose TEXT NOT NULL CHECK (purpose IN ('invite', 'password_reset')),
    created_by BIGINT REFERENCES auth_users(id) ON DELETE SET NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    expires_at TIMESTAMPTZ NOT NULL,
    consumed_at TIMESTAMPTZ
);

CREATE INDEX IF NOT EXISTS auth_user_invitations_expiry_idx
    ON auth_user_invitations(expires_at)
    WHERE consumed_at IS NULL;

ALTER TABLE public.appointment_requests
    DROP CONSTRAINT IF EXISTS appointment_requests_status_check;

ALTER TABLE public.appointment_requests
    ADD CONSTRAINT appointment_requests_status_check
        CHECK (status IN (
            'Pending', 'Under Review', 'Assigned', 'Accepted',
            'Confirmed', 'Rescheduled', 'Completed', 'Cancelled', 'Declined'
        ));

ALTER TABLE public.appointment_requests
    ADD COLUMN IF NOT EXISTS assigned_to_user_id BIGINT
        REFERENCES auth_users(id) ON DELETE SET NULL;

CREATE INDEX IF NOT EXISTS appointment_requests_assignee_status_idx
    ON public.appointment_requests(assigned_to_user_id, status, preferred_date);

ALTER TABLE admin_activity
    ADD COLUMN IF NOT EXISTS appointment_request_id BIGINT
        REFERENCES public.appointment_requests(id) ON DELETE SET NULL;
