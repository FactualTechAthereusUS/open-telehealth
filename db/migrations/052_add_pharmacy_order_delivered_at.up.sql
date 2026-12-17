-- Patient-confirmed delivery. No pharmacy reports actual delivery — LifeFile's
-- last status is "Rx Shipping Pickup" (the carrier collected the box), so the
-- patient is the only source we have. The portal asks "has it arrived?" once the
-- order is shipped, and this records their answer.
--
-- It also gates the first-injection guidance email: sent on confirmation, or by
-- the fallback job once enough transit time has passed (so a patient who never
-- logs in still gets the guidance).
ALTER TABLE pharmacy_orders ADD COLUMN delivered_at TIMESTAMPTZ;

-- delivery_email_sent_at is separate from delivered_at so the email fires exactly
-- once, whether it was triggered by the patient confirming or by the fallback.
ALTER TABLE pharmacy_orders ADD COLUMN delivery_email_sent_at TIMESTAMPTZ;
