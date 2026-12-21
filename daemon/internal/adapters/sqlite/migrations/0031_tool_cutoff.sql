ALTER TABLE template_settings ADD COLUMN tool_cutoff INTEGER NOT NULL DEFAULT 1 CHECK (tool_cutoff IN (0, 1));
