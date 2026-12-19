-- Store the upstream account selected by the gateway for each IQ test run.
ALTER TABLE iq_test_runs ADD COLUMN IF NOT EXISTS account_id BIGINT;
