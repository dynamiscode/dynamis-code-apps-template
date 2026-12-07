ALTER TABLE files ADD COLUMN writer_fenced INTEGER NOT NULL DEFAULT 0 CHECK (writer_fenced IN (0, 1));
