-- Independent daily rewards module. Never change previously applied migrations.
CREATE TABLE IF NOT EXISTS xingxing_wheel_config (
    id SMALLINT PRIMARY KEY CHECK (id = 1),
    version BIGINT NOT NULL CHECK (version > 0),
    settings JSONB NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS xingxing_wheel_config_history (
    version BIGINT PRIMARY KEY,
    settings JSONB NOT NULL,
    actor_id BIGINT REFERENCES users(id),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS xingxing_wheel_draws (
    id BIGSERIAL PRIMARY KEY,
    user_id BIGINT NOT NULL REFERENCES users(id),
    activity_date DATE NOT NULL,
    config_version BIGINT NOT NULL REFERENCES xingxing_wheel_config_history(version),
    prize_id VARCHAR(64) NOT NULL,
    prize_name VARCHAR(80) NOT NULL,
    amount_cents BIGINT NOT NULL CHECK (amount_cents > 0),
    created_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp(),
    CONSTRAINT xingxing_wheel_one_draw_per_day UNIQUE (user_id, activity_date)
);
CREATE INDEX IF NOT EXISTS xingxing_wheel_draws_day_idx ON xingxing_wheel_draws (activity_date);
CREATE INDEX IF NOT EXISTS xingxing_wheel_draws_user_history_idx ON xingxing_wheel_draws (user_id, id DESC);

INSERT INTO xingxing_wheel_config (id, version, settings) VALUES (1, 1,
    '{"enabled":false,"daily_budget_usd":"5.00","prizes":[{"id":"daily","name":"日常小确幸","amount_usd":"0.01","probability_bps":8500},{"id":"double","name":"双份好心情","amount_usd":"0.02","probability_bps":1000},{"id":"inspiration","name":"灵感加油包","amount_usd":"0.05","probability_bps":400},{"id":"lucky","name":"今天的幸运儿","amount_usd":"0.10","probability_bps":100}]}')
ON CONFLICT (id) DO NOTHING;
INSERT INTO xingxing_wheel_config_history (version, settings)
SELECT version, settings FROM xingxing_wheel_config WHERE id = 1
ON CONFLICT (version) DO NOTHING;
