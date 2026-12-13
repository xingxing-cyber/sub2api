-- A NULL price clears only the selected mode, retaining the audit history.
ALTER TABLE xingxing_account_cost_rules
    ADD COLUMN cost_mode TEXT NOT NULL DEFAULT 'multiplier',
    ADD COLUMN image_price NUMERIC(14,8) CHECK (image_price > 0 AND image_price <= 10000),
    ADD CONSTRAINT xingxing_purchase_mode_check CHECK (
        (cost_mode = 'multiplier' AND image_price IS NULL) OR
        (cost_mode = 'image' AND multiplier IS NULL)
    );
