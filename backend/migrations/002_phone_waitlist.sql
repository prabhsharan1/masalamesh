-- MasalaMesh Migration 002: Phone Verification, Per-Slot Capacity, Waitlist & SMS Inbox
-- Idempotent DDL; also auto-applied by PostgresStore.EnsureReservationSchema on startup.

ALTER TABLE reservations
    ADD COLUMN IF NOT EXISTS phone_number TEXT NOT NULL DEFAULT '';

ALTER TABLE reservations
    ADD COLUMN IF NOT EXISTS verification_code TEXT NOT NULL DEFAULT '';

ALTER TABLE reservations
    ADD COLUMN IF NOT EXISTS slot_bucket TEXT NOT NULL DEFAULT '';

UPDATE reservations
SET slot_bucket = to_char(slot_ts AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI"Z"')
WHERE slot_bucket = '';

CREATE INDEX IF NOT EXISTS idx_reservations_slot_bucket_status
    ON reservations (slot_bucket, status);

CREATE INDEX IF NOT EXISTS idx_reservations_verification_code
    ON reservations (verification_code);

CREATE INDEX IF NOT EXISTS idx_reservations_phone_number
    ON reservations (phone_number);

CREATE TABLE IF NOT EXISTS waitlist_entries (
    id                UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    verification_code TEXT NOT NULL UNIQUE,
    guest_name        TEXT NOT NULL CHECK (char_length(trim(guest_name)) BETWEEN 1 AND 120),
    phone_number      TEXT NOT NULL,
    party_size        INT NOT NULL CHECK (party_size BETWEEN 1 AND 20),
    slot_ts           TIMESTAMPTZ NOT NULL,
    slot_bucket       TEXT NOT NULL,
    dietary_notes     TEXT NOT NULL DEFAULT '',
    status            TEXT NOT NULL DEFAULT 'WAITING' CHECK (status IN ('WAITING', 'NOTIFIED', 'CLAIMED', 'CANCELLED')),
    notified_at       TIMESTAMPTZ,
    created_at        TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_waitlist_slot_status_created
    ON waitlist_entries (slot_bucket, status, created_at);

CREATE INDEX IF NOT EXISTS idx_waitlist_phone
    ON waitlist_entries (phone_number);

CREATE TABLE IF NOT EXISTS sms_notifications (
    id                UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    phone_number      TEXT NOT NULL,
    verification_code TEXT NOT NULL DEFAULT '',
    kind              TEXT NOT NULL,
    message           TEXT NOT NULL,
    delivery_mode     TEXT NOT NULL DEFAULT 'IN_APP_SIMULATED',
    created_at        TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_sms_phone_created
    ON sms_notifications (phone_number, created_at DESC);
