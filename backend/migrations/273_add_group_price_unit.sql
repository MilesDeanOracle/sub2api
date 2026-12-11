-- Display-only price unit label for group pricing (e.g. ¥); empty keeps the
-- default "$" prefix. This never affects stored prices or billing amounts.
ALTER TABLE groups
    ADD COLUMN IF NOT EXISTS price_unit VARCHAR(8) NOT NULL DEFAULT '';
