-- Add configurable failure retries and per-run retry tracking.
ALTER TABLE iq_test_config ADD COLUMN IF NOT EXISTS max_retries INT NOT NULL DEFAULT 3;
ALTER TABLE iq_test_runs ADD COLUMN IF NOT EXISTS retry_count INT NOT NULL DEFAULT 0;
