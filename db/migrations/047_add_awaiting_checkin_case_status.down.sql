ALTER TABLE cases DROP CONSTRAINT cases_status_check;
ALTER TABLE cases ADD CONSTRAINT cases_status_check CHECK (status IN (
    'draft', 'awaiting_payment',
    'awaiting_doctor_review', 'awaiting_info', 'awaiting_patient_response',
    'approved', 'rejected', 'completed'
));
