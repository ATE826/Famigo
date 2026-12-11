ALTER TABLE site_appearance
    ADD COLUMN release_notifications_enabled BOOLEAN NOT NULL DEFAULT true;

CREATE TABLE site_release_notifications (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    release_key TEXT NOT NULL UNIQUE CHECK (char_length(release_key) BETWEEN 1 AND 128),
    body TEXT NOT NULL CHECK (char_length(body) BETWEEN 1 AND 5000),
    status TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'published', 'skipped')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
