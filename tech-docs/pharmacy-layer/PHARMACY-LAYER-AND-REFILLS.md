# 💊 Pharmacy Layer & Refills — Data Flow

> Every box is its **own physician-signed Rx** (LifeFile honors **no refills**). A **check-in gates the next box at the 90-day boundary**. Refill differences live **only** in the pharmacy layer — the release flow never branches on pharmacy name.
> ✅ Built = pharmacy gateway + policy, `pharmacy_orders` + outbox worker, case ladder (renewal → approve → order), the 90-day check-in (submit + physician queue) · 🚧 Pending = the gate rule, the general refill service, physician approve-from-check-in, policy-driven `rxType`, box cadence

---

## 1. The happy path — releasing the next box

```mermaid
flowchart TD
    A([Next box due]) --> B{Crosses the<br/>90-day boundary?}
    B -- no --> S[Awaiting physician signature]
    B -- yes --> C[Check-in required<br/>check_ins = pending]
    C --> D[Patient submits<br/>POST /patient/check-in<br/>check_ins = submitted]
    D --> E{Physician reviews<br/>the answers}
    E -- red flag --> H[Hold / adjust]
    E -- ok --> S
    S --> F[Physician signs the box<br/>prescriptions + pharmacy_orders pending<br/>check_ins = reviewed]
    F --> G[Build Rx per PharmacyPolicy<br/>LifeFile → rxType new, refills 0]
    G --> J[Outbox worker → PharmacyGateway]
    J --> K([Ship])
```

**Points:**

- **Gate is 90-day rolling** — monthly: before order **4, 7, 10** (3×28 ≈ 84 days). 84-day boxes: **every box after the first**.
- **Non-gated orders skip the check-in** — monthly 1–3, 5–6… go straight to the physician signature.
- **Physician signs every box** — no refills, so each box is a fresh e-signed Rx. Gated boxes add an **answer review** first; a red flag holds the box.
- **Both paths converge** — at *physician signs*. One release flow, not two.
- **Pharmacy decides the Rx shape** — the refill service reads `PharmacyPolicy` (new Rx vs refill). It **never** names a pharmacy.
- **One transmit path** — the outbox worker sends the pending order through that pharmacy's gateway; the webhook flips it to **shipped**.

---

## 2. Gated vs non-gated order

The two scenarios are the **same flow** — the gate is the only difference.

| | Non-gated (mo 1–3, 5–6…) | Gated (mo 4, 7, 10… · every 84-day box) |
|---|---|---|
| Check-in required | ❌ | ✅ (patient submits first) |
| Physician signs the box | ✅ | ✅ (+ reviews the answers) |
| New signed Rx (LifeFile) | ✅ | ✅ |
| What holds it back | nothing — sign & ship | the 90-day check-in |

---

## 3. Box status machine

```mermaid
stateDiagram-v2
    direction TB
    [*] --> due: next box scheduled
    due --> awaiting_signature: does NOT cross 90-day boundary
    due --> awaiting_checkin: crosses 90-day boundary
    awaiting_checkin --> checkin_submitted: patient submits
    checkin_submitted --> awaiting_signature: review OK
    checkin_submitted --> held: red flag
    awaiting_signature --> approved: physician signs (new Rx)
    approved --> transmitting: pharmacy_order created
    transmitting --> shipped: gateway confirms
```

> The gate is the **only** fork. Both paths converge on `awaiting_signature` — we build **one** release flow, not two.

**Where each box state lives** — a box = a `cases` row (`cases.box_sequence` = 1, 2, 3…). There is **no single `box_status` column**; the state is the combination of these three:

| Box state | `cases.status` | `check_ins.status` (gated only) | `pharmacy_orders` |
|---|---|---|---|
| `due` | new row · `box_sequence = N` | — | — |
| `awaiting_checkin` | held pre-review † | `pending` | — |
| `checkin_submitted` | held pre-review † | `submitted` | — |
| `held` (red flag) | `awaiting_info` | `submitted` | — |
| `awaiting_signature` | `awaiting_doctor_review` | `reviewed` | — |
| `approved` | `approved` | `reviewed` | `transmit_status = pending` |
| `transmitting` | `approved` | — | `transmit_status: pending → sent` |
| `shipped` | `completed` | — | `fulfillment_status = shipped` |

† How the case is held during the check-in gate (a new pre-review status vs. keeping it out of the doctor queue) is a **to-build decision** — see §9.

---

## 4. Where "refill differs per pharmacy" lives

Only in the fulfilment layer — `PharmacyPolicy` (data) + `PharmacyGateway` (strategy).

| | LifeFile (wired) | Refill pharmacy (future) |
|---|---|---|
| Policy | `HonorsRefills: false` | `HonorsRefills: true` |
| Rx per box | new e-signed Rx every box | standing refills on one Rx |
| `rxType` / `refills` | `new` / `0` | `refill` / `N` |
| Transmit | LifeFile gateway | its own gateway impl |

> **Add a pharmacy = new gateway impl + one policy row.** Gate, refill service, and the release flow stay untouched.

---

## 5. Tables touched

```mermaid
flowchart LR
    subgraph gate["① Gate"]
        CI[(check_ins<br/>pending → submitted)]:::w
    end
    subgraph sign["② Approve / sign"]
        CI2[(check_ins<br/>→ reviewed)]:::w
        RX[(prescriptions<br/>INSERT box)]:::w
        PO[(pharmacy_orders<br/>transmit = pending)]:::w
        CS[(cases<br/>renewal → approved)]:::w
    end
    subgraph ship["④ Transmit"]
        PO2[(pharmacy_orders<br/>→ shipped)]:::w
    end
    classDef w fill:#e6f4ea,stroke:#34a853;
```

| Table | Step | Op | What |
|---|---|---|---|
| `check_ins` | ① | 🟢 write | `pending → submitted` |
| `check_ins` | ② | 🟢 write | `→ reviewed` |
| `prescriptions` | ② | 🟢 write | INSERT one row per box (hash + attestation) |
| `pharmacy_orders` | ② | 🟢 write | INSERT `transmit_status = pending` |
| `cases` | ② | 🟢 write | renewal box: `awaiting_doctor_review → approved` |
| `pharmacy_orders` | ④ | 🟢 write | `→ shipped` (webhook) |

---

## 6. Two rules that explain everything

1. **Every box is a new signed Rx** — LifeFile honors no refills.
2. **The check-in gates the 90-day boundary** — nothing ships past it without a check-in.

---

## ✅ Built today

- `PharmacyGateway` strategy + LifeFile (LifeFile) impl · `PharmacyPolicy` + `pharmacies` table (`HonorsRefills`, BUD, `BoxesForPlan()`).
- `pharmacy_orders` + the outbox/transmit worker (off by a dev flag).
- Case ladder: renewal (reorder box) → doctor queue → approve → prescription + pharmacy_order.
- The 90-day check-in itself (patient submit + physician queue + history).

## 🚧 Still pending

- **The gate rule** — compute "crosses the 90-day boundary?" from the last check-in (or program start).
- **The general refill service** — pick next box → evaluate gate → on approval create the next Rx + order. Reuses the case-approve building block.
- **Physician approve-from-check-in** — `submitted → reviewed` + release the box (Refills card is view-only today).
- **Policy-driven `rxType`** — the order builder hardcodes `new` / `0`; read `PharmacyPolicy.HonorsRefills` instead.
- **Box cadence** — the per-plan schedule of boxes and which ones are gated.

> Keep it lean: only LifeFile is wired. **Don't** add a gateway registry or second-pharmacy scaffolding until pharmacy #2 is real — the gateway + policy seam is already the extension point.
