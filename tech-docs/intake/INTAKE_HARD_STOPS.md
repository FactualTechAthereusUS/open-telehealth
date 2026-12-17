# Your Company — Intake Hard Stops (who we block, and why)

> Some intake answers mean we can **never** prescribe — a doctor would reject them 100% of
> the time. For those, we stop the person on the spot instead of letting them finish the quiz
> and pay. This doc lists every question that can block, which answer blocks, and where they
> land. Everything else (the judgment calls) is left for the physician. Keep this in sync with
> the intake flow and the backend Submit check.

## Two tiers

1. **Hard stop** — the answer is an absolute no. The person is sent to a dead-end
   "not eligible" screen and cannot continue or pay. Enforced twice: on the screen (for
   experience) and again on the backend at Submit (so it can't be skipped).
2. **Physician review** — everything else. The person finishes intake, pays, and a licensed
   doctor decides. These show up as flags for the doctor, not as blocks.

Only tier 1 is in this doc.

---

## The hard stops (summary)

| # | Answer that blocks | Screen it fires on | Can they qualify later? |
|---|---|---|---|
| 1 | Under 18 (from date of birth) | Age (sex + DOB) | Yes — when they turn 18 |
| 2 | Pregnant · trying to conceive · breastfeeding · gave birth in last 6 months | Pregnancy | Yes — later |
| 3 | BMI below 18.5 (underweight) | BMI (step 1) | Maybe |
| 4 | Personal or family history of MTC or MEN2 | Contraindications | **No — never** |
| 5 | Active cancer (in treatment) | Contraindications | Maybe — after treatment |
| 6 | Known allergy / prior serious reaction to semaglutide or tirzepatide | Contraindications | **No — never** |
| 7 | Pancreatitis that is **active or ongoing** | Pancreatitis | Yes — if it resolves |

**"Never"** = we must not retarget them later (their lead is marked `disqualified`).
**"Yes / Maybe"** = a temporary stop; they may come back, so the lead stays a normal lead.

---

## Each question in detail

### 1. Age — the sex + date-of-birth screen
- Age is calculated from the birth date.
- **Blocks if:** age is under 18.
- **Message:** "You need to be 18 or older to continue."

### 2. Pregnancy — asked to women only
Options: Currently pregnant · Trying to conceive · Currently breastfeeding · Given birth in the last 6 months · None of the above.
- **Blocks if:** any option except "None of the above."
- **Message:** "GLP-1 care isn't safe during pregnancy or while nursing."

### 3. BMI — the height/weight screen (step 1)
- BMI is calculated from height and weight.
- **Blocks if:** BMI is below 18.5. GLP-1 is a weight-loss medicine, not for people at or below a healthy weight.
- **Message:** "GLP-1 therapy isn't the right fit."

### 4, 5, 6. Contraindications screen
Options the person can select: Personal or family history of MTC or MEN2 · Known allergy to semaglutide or tirzepatide · Active cancer · End-stage kidney or liver disease · Current suicidal thoughts or a prior attempt.
- **Blocks if:** MTC/MEN2 **or** known allergy **or** active cancer. Each has its own screen and wording.
- **Does NOT block (goes to the doctor):** end-stage kidney/liver disease, and suicidal thoughts/attempt — see "Not a hard stop" below.
- **Messages:** MTC/MEN2 → "GLP-1 isn't safe with a history of MTC or MEN2." · cancer → "GLP-1 isn't the right fit during active cancer treatment." · allergy → "A prior serious reaction to GLP-1 rules this out."

### 7. Pancreatitis — the pancreatitis screen
Options: Pancreatitis, active or ongoing · Pancreatitis, past and now resolved · Type 1 diabetes · Diabetic ketoacidosis (DKA) · None of the above.
- **Blocks if:** "active or ongoing" only.
- **Does NOT block:** "past and now resolved" → goes to the doctor (FDA lists prior pancreatitis as a *limitation of use*, not an absolute contraindication). Type 1 diabetes and DKA → see the open question below.
- **Message:** "GLP-1 isn't safe during active pancreatitis."

---

## Not a hard stop — the doctor decides

These come up in intake but we let the person continue; the physician reviews them as flags:

- Resolved / past pancreatitis — FDA: not an absolute contraindication.
- End-stage kidney or liver disease — usable, especially tirzepatide (case data supports it).
- Suicidal thoughts / prior attempt — the FDA reviewed GLP-1s, found no increased risk, and is removing that warning from the labels.
- Severe GI conditions, organ transplant on anti-rejection meds, active alcohol/opioid dependence.
- Prior or current GLP-1 use.
- BMI 27–30 without a qualifying weight-related condition (borderline — the doctor's call).

---

## Where the block is enforced

- **On the screen (live now):** the intake routes to a dead-end "not eligible" screen — no
  Continue, no way to reach checkout. Each screen has a **Go back** button so a misclick or a
  DOB typo can be corrected.
- **Leads (built):** a hard stop happens after the email is captured (email is step 2, the
  medical questions come later), so a blocked person is already a lead. A **permanent** stop
  (MTC/MEN2 or GLP-1 allergy) calls `POST /intake/disqualify`, which flips that lead to
  `disqualified` so win-back never contacts them. Temporary stops leave the lead open.

We deliberately do **not** re-check hard stops on the backend at Submit: a blocked person never
reaches Submit anyway, and the intake is self-reported, so a determined person would just lie
rather than trip a server check. The screen is the gate; the disqualify call is only lead
hygiene.

---

## Open question — Type 1 diabetes / DKA

The backend's doctor-facing flag engine already marks Type 1 diabetes and DKA as **red**
(absolute). But they are **not** in the hard-stop list above, so today they flow to the doctor.
Decide whether these should also hard-stop at intake.

---

