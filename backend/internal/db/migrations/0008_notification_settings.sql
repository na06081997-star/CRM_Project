CREATE TABLE notification_settings (
    key        text PRIMARY KEY,
    enabled    boolean NOT NULL,
    lead_days  integer CHECK (lead_days BETWEEN 1 AND 30),
    updated_at timestamptz NOT NULL DEFAULT now()
);

ALTER TABLE bookings ADD COLUMN reminder_sent_at timestamptz;
ALTER TABLE contracts ADD COLUMN reminder_sent_at timestamptz;
ALTER TABLE contracts ADD COLUMN expiry_notified_at timestamptz;
