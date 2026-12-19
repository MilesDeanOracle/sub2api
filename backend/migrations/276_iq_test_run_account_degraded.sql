-- Mark runs whose upstream account was degraded/cleared by an administrator.
ALTER TABLE iq_test_runs ADD COLUMN IF NOT EXISTS account_degraded BOOLEAN NOT NULL DEFAULT false;
