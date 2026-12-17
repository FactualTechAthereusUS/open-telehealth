-- The prescriber's "significant difference" statement (FDA 503A): why this
-- compounded GLP-1 is not essentially a copy of the commercial product. Required
-- by LifeFile on compounded drug lines. Defaulted server-side at approval and
-- editable by the physician on the review screen; sent to the pharmacy verbatim.
ALTER TABLE prescriptions ADD COLUMN clinical_difference_statement TEXT NOT NULL DEFAULT '';
