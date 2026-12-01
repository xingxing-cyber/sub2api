-- Independent hourly artwork probe; the old intelligence tables stay intact.
CREATE TABLE IF NOT EXISTS xingxing_pelican_rounds (
    id BIGSERIAL PRIMARY KEY,
    group_id BIGINT NOT NULL REFERENCES groups(id) ON DELETE CASCADE,
    slot TIMESTAMPTZ NOT NULL,
    checked_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    status TEXT NOT NULL CHECK (status IN ('running','success','failed','incomplete','unavailable')),
    svg TEXT NOT NULL DEFAULT '' CHECK (octet_length(svg) <= 65536),
    latency_ms INTEGER NOT NULL DEFAULT 0,
    attempts JSONB NOT NULL DEFAULT '[]'::jsonb,
    UNIQUE(group_id,slot)
);
CREATE INDEX IF NOT EXISTS xingxing_pelican_history_idx ON xingxing_pelican_rounds(group_id,checked_at DESC);
