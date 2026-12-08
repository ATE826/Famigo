CREATE TABLE site_appearance (
    singleton BOOLEAN PRIMARY KEY DEFAULT true CHECK (singleton),
    new_year_since TIMESTAMPTZ
);
INSERT INTO site_appearance (singleton) VALUES (true);

CREATE TABLE site_new_year_greetings (
    year INTEGER PRIMARY KEY,
    sent_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
