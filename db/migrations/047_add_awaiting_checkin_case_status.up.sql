-- A gated box (a quarter start that needs a 90-day check-in) gets its case created
-- when its renewal payment lands, held in 'awaiting_checkin' so it stays OUT of the
-- doctor's normal review queue until the patient's check-in is approved — at which
-- point the same case is signed. The case's stripe_invoice_id is the box's payment
-- record (single source of truth); no payment state is duplicated onto check_ins.
ALTER TABLE cases DROP CONSTRAINT cases_status_check;
ALTER TABLE cases ADD CONSTRAINT cases_status_check CHECK (status IN (
    'draft', 'awaiting_payment',
    'awaiting_doctor_review', 'awaiting_info', 'awaiting_patient_response',
    'awaiting_checkin',
    'approved', 'rejected', 'completed'
));
