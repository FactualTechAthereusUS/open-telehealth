-- Rename the case status 'pending' -> 'awaiting_doctor_review'. It's clearer:
-- a paid case sits in the doctor's review queue. (No flag engine; cases enter
-- this state straight after checkout.)
ALTER TABLE cases DROP CONSTRAINT cases_status_check;

UPDATE cases SET status = 'awaiting_doctor_review' WHERE status = 'pending';

ALTER TABLE cases ALTER COLUMN status SET DEFAULT 'awaiting_doctor_review';

ALTER TABLE cases ADD CONSTRAINT cases_status_check CHECK (status IN (
    'draft', 'awaiting_payment',
    'awaiting_doctor_review', 'awaiting_info', 'awaiting_patient_response',
    'approved', 'rejected', 'completed'
));
