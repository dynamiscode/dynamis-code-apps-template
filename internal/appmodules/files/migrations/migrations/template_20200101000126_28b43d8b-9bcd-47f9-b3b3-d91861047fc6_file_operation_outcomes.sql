ALTER TABLE files ADD COLUMN outcome TEXT CHECK (outcome IN ('failed', 'canceled', 'limit'));
ALTER TABLE files ADD COLUMN cleaned_at TEXT;
