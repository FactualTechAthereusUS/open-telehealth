-- Request-info Q&A thread on the case: append-only rounds of
-- {question, asked_at, answer, answered_at}. Turn-based by case status
-- (physician asks while awaiting_doctor_review, patient answers while
-- awaiting_info), so concurrent writers cannot interleave.
ALTER TABLE cases ADD COLUMN info_requests JSONB NOT NULL DEFAULT '[]';
