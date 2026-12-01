ALTER TABLE xingxing_pelican_rounds
    ADD COLUMN IF NOT EXISTS html TEXT NOT NULL DEFAULT '' CHECK (octet_length(html) <= 262144),
    ADD COLUMN IF NOT EXISTS prompt_version INTEGER NOT NULL DEFAULT 1;
