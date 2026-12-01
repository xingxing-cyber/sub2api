-- Preserve existing Sol artwork; each model gets its own schedule and history.
ALTER TABLE xingxing_pelican_rounds
    ADD COLUMN IF NOT EXISTS model TEXT NOT NULL DEFAULT 'gpt-6.2-sol';
ALTER TABLE xingxing_pelican_rounds
    DROP CONSTRAINT IF EXISTS xingxing_pelican_rounds_group_id_slot_key;
CREATE UNIQUE INDEX IF NOT EXISTS xingxing_pelican_group_model_slot_idx
    ON xingxing_pelican_rounds(group_id, model, slot);
CREATE INDEX IF NOT EXISTS xingxing_pelican_model_history_idx
    ON xingxing_pelican_rounds(group_id, model, slot DESC);
