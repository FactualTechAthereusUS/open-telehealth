-- First-touch ad attribution, one row per patient, written at intake submit.
-- The long-term backup: rescues attribution for cross-device or >7-day-later
-- purchases when the per-checkout meta_attribution row is missing. First-touch
-- only — patient_id is the PK, so INSERT ... ON CONFLICT DO NOTHING never
-- overwrites the original ad click. No PHI here (only ad-click ids + UTMs).
CREATE TABLE user_attribution (
    patient_id       UUID PRIMARY KEY REFERENCES patients(id) ON DELETE CASCADE,
    fbclid           TEXT,
    gclid            TEXT,
    ttclid           TEXT,
    utm_source       TEXT,
    utm_medium       TEXT,
    utm_campaign     TEXT,
    utm_content      TEXT,
    utm_term         TEXT,
    utm_id           TEXT,
    affiliate_ref    TEXT,
    landing_url      TEXT,
    landing_referer  TEXT,
    landing_at       TIMESTAMPTZ NOT NULL,
    created_at       TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_user_attribution_fbclid ON user_attribution(fbclid) WHERE fbclid IS NOT NULL;
