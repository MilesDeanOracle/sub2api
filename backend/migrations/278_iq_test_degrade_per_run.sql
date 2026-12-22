-- Degradation now marks only the selected run rather than every run sharing the account.
-- Clear legacy account-wide marks left by the previous behavior.
UPDATE iq_test_runs SET account_degraded=false, updated_at=now() WHERE account_degraded=true;
