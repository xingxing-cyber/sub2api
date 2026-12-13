-- Append-only procurement prices, independent of billing and scheduler multipliers.
-- A correction at the same instant supersedes the old row without losing its audit trail.
CREATE TABLE IF NOT EXISTS xingxing_account_cost_rules (
    id BIGSERIAL PRIMARY KEY,
    account_id BIGINT NOT NULL,
    effective_at TIMESTAMPTZ NOT NULL,
    multiplier NUMERIC(14,8) CHECK (multiplier > 0 AND multiplier <= 10000),
    estimated BOOLEAN NOT NULL DEFAULT FALSE,
    note VARCHAR(160) NOT NULL DEFAULT '',
    actor_id BIGINT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS xingxing_cost_rules_timeline_idx ON xingxing_account_cost_rules
    (account_id, effective_at DESC, id DESC);
