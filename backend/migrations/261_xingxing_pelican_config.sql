-- Null preserves the existing hourly, both-models behavior until configured.
ALTER TABLE channel_monitor_v2_config ADD COLUMN IF NOT EXISTS pelican_config JSONB;
