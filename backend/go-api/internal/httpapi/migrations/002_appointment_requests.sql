CREATE TABLE IF NOT EXISTS public.appointment_requests (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    first_name VARCHAR(100) NOT NULL,
    last_name VARCHAR(100) NOT NULL,
    phone_country_iso2 CHAR(2) NOT NULL,
    phone_country_code VARCHAR(10) NOT NULL,
    phone_number VARCHAR(30) NOT NULL,
    phone_e164 VARCHAR(20) NOT NULL,
    email VARCHAR(255) NOT NULL,
    who_needs_care VARCHAR(100) NOT NULL,
    primary_service VARCHAR(100) NOT NULL,
    preferred_date DATE,
    preferred_time VARCHAR(20),
    additional_notes TEXT,
    status VARCHAR(30) NOT NULL DEFAULT 'Pending'
        CHECK (status IN ('Pending', 'Confirmed', 'Cancelled')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_appointment_requests_status
    ON public.appointment_requests(status);

CREATE INDEX IF NOT EXISTS idx_appointment_requests_created_at
    ON public.appointment_requests(created_at DESC);
