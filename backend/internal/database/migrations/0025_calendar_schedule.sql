ALTER TABLE events ADD COLUMN reminder_minutes INTEGER CHECK (reminder_minutes IN (30,60,120,1440,2880,10080));
ALTER TABLE events ADD COLUMN recurrence JSONB NOT NULL DEFAULT '{}';
CREATE TABLE event_reminder_deliveries (
 event_id UUID NOT NULL REFERENCES events(id) ON DELETE CASCADE,
 occurs_at TIMESTAMPTZ NOT NULL,
 created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
 PRIMARY KEY(event_id,occurs_at)
);
