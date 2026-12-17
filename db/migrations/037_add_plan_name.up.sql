-- Generic, customer-safe plan label for the Meta Purchase event's content_name.
-- MUST stay generic (plan length + brand only) — never the molecule, "weight loss",
-- "GLP-1", or any condition. Same label for both products of a given plan (sema and
-- tirz 3-month are both "Your Company 3-Month Plan") so it reveals nothing clinical.
-- Single source of truth: lives only here. Checkout + the Purchase webhook resolve
-- it by (product, plan) — no snapshot copy elsewhere.
ALTER TABLE plan_prices ADD COLUMN plan_name TEXT;

UPDATE plan_prices SET plan_name = CASE plan
    WHEN 'monthly'      THEN 'Your Company Monthly Plan'
    WHEN 'three_month'  THEN 'Your Company 3-Month Plan'
    WHEN 'six_month'    THEN 'Your Company 6-Month Plan'
    WHEN 'twelve_month' THEN 'Your Company 12-Month Plan'
END;
