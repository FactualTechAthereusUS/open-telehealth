ALTER TABLE cases DROP CONSTRAINT cases_status_check;

UPDATE cases SET status = 'pending' WHERE status = 'awaiting_doctor_review';

ALTER TABLE cases ALTER COLUMN status SET DEFAULT 'pending';

ALTER TABLE cases ADD CONSTRAINT cases_status_check CHECK (status IN (
    'draft', 'awaiting_payment',
    'pending', 'awaiting_info', 'awaiting_patient_response',
    'approved', 'rejected', 'completed'
));
