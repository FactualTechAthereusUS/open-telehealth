-- Retargeting foundation: a lead is captured at screen 1 (email + name) BEFORE any
-- account exists, so mid-funnel abandoners (who never reach submit, and thus have no
-- users/patients row) can be chased later. last_step + answers are personalization
-- hooks left empty for now; the win-back sender (worker / admin API) is built later.
CREATE TABLE leads (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    email VARCHAR(255) NOT NULL UNIQUE,
    first_name VARCHAR(100),

    status VARCHAR(20) NOT NULL DEFAULT 'open',
    last_step VARCHAR(50),
    answers JSONB NOT NULL DEFAULT '{}',

    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    converted_at TIMESTAMPTZ,

    CONSTRAINT leads_status_check CHECK (status IN ('open', 'converted'))
);

CREATE INDEX idx_leads_status ON leads(status);

CREATE TRIGGER trigger_leads_updated_at
    BEFORE UPDATE ON leads
    FOR EACH ROW
    EXECUTE FUNCTION update_updated_at_column();
