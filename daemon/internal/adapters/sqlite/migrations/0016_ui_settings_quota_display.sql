DROP TABLE IF EXISTS ui_settings;

CREATE TABLE ui_settings (
    id            INTEGER PRIMARY KEY CHECK (id = 1),
    quota_display TEXT NOT NULL CHECK (quota_display IN ('used', 'remaining')),
    updated_at    INTEGER NOT NULL
) STRICT;
