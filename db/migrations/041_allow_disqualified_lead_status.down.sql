UPDATE leads SET status = 'open' WHERE status = 'disqualified';
ALTER TABLE leads DROP CONSTRAINT leads_status_check;
ALTER TABLE leads ADD CONSTRAINT leads_status_check CHECK (status IN ('open', 'converted'));
