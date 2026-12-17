-- name: UpsertLead :exec
-- Captured at screen 1 (piggybacked on the email check). Re-entering the same email
-- just refreshes the name; a converted lead is left converted.
INSERT INTO leads (email, first_name)
VALUES ($1, $2)
ON CONFLICT (email) DO UPDATE SET first_name = EXCLUDED.first_name, updated_at = NOW();

-- name: MarkLeadConverted :exec
-- At submit: the lead became a real patient.
UPDATE leads SET status = 'converted', converted_at = NOW()
WHERE email = $1 AND status = 'open';

-- name: MarkLeadDisqualified :exec
-- A mid-funnel lead hit a PERMANENT hard stop (MTC/MEN2 or a prior GLP-1 allergic
-- reaction) and is medically ineligible for good. Only an open lead can be
-- disqualified; a converted one already became a patient. last_step records the
-- reason (e.g. "mtc_men2") for analytics.
UPDATE leads SET status = 'disqualified', last_step = $2
WHERE email = $1 AND status = 'open';
