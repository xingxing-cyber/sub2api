-- Reuse compact histograms and existing retention/rollups. output_tps stores
-- per-request generated token speed, rounded to an upper bound in 5 tok/s bins.
ALTER TABLE channel_monitor_v2_latency_histograms_1m
    DROP CONSTRAINT IF EXISTS channel_monitor_v2_latency_histograms_1m_metric_check;
ALTER TABLE channel_monitor_v2_latency_histograms_1m
    ADD CONSTRAINT channel_monitor_v2_latency_histograms_1m_metric_check
    CHECK (metric IN ('ttft','duration','output_tps'));
ALTER TABLE channel_monitor_v2_latency_histograms_rollup
    DROP CONSTRAINT IF EXISTS channel_monitor_v2_latency_histograms_rollup_metric_check;
ALTER TABLE channel_monitor_v2_latency_histograms_rollup
    ADD CONSTRAINT channel_monitor_v2_latency_histograms_rollup_metric_check
    CHECK (metric IN ('ttft','duration','output_tps'));
