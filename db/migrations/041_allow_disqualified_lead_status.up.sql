-- A third lead state. A mid-funnel lead that hit a PERMANENT hard stop (MTC/MEN2
-- or a prior GLP-1 allergic reaction) is medically ineligible for good, so win-back
-- retargeting must never contact it. `last_step` records which stop, for analytics.
ALTER TABLE leads DROP CONSTRAINT leads_status_check;
ALTER TABLE leads ADD CONSTRAINT leads_status_check CHECK (status IN ('open', 'converted', 'disqualified'));
