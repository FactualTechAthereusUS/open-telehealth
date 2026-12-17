# Security and compliance

Read this before you point this software at a single real patient.

## This software does not make you compliant

Running a telehealth business is a regulated activity. The code in this
repository is one component of a compliant operation, not a substitute for one.
Everything below is yours to obtain, and none of it ships in the box:

- **Licensed prescribers**, licensed in every state where you treat patients
- A **telehealth-appropriate practice structure** for your jurisdiction, which in
  much of the United States means a professional corporation and a management
  services agreement rather than a tech company employing doctors directly
- **A licensed pharmacy** with its own permits, and a written agreement with it
- **A HIPAA Business Associate Agreement** with every vendor that can touch
  patient data: your host, your database provider, your email provider, your
  error tracker, your analytics
- **Payment processing approval** for healthcare, which most processors gate
  behind a review
- Where you handle controlled substances, compliance with the **Ryan Haight Act**
  and the relevant DEA requirements
- Your own **privacy policy, terms of service, and consent flows**

Open-source code does not transfer any of that. Nobody is going to accept
"I used a GitHub repo" as a defence.

## Known gaps you should close

These are honest, specific weaknesses in this codebase. They were acceptable
trade-offs for one operator who knew about them. They should not be invisible to
you.

| Gap | What to do |
|---|---|
| **No audit log.** There is no tamper-evident record of who viewed or changed which patient record. | HIPAA expects access logging. Add it before real PHI. |
| **No encryption at rest in the app layer.** PHI sits in plain columns. | Rely on database-level encryption at minimum, and consider column-level encryption for the most sensitive fields. |
| **PHI can reach your logs.** `LOG_REQUESTS=true` logs request bodies, and intake bodies contain medical answers. | Set `LOG_REQUESTS=false` in production, or add redaction before you turn it on. |
| **No rate limiting.** Login and password reset endpoints are not throttled. | Put a rate limiter in front, at the application or the proxy. |
| **No monitoring or alerting.** Nothing tells you when a TLS certificate expires, a worker dies or webhooks stop arriving. | Add uptime checks and certificate expiry alerts. A silent webhook failure means patients pay and no doctor ever sees them. |
| **Light test coverage.** 13 test files for 149 source files. | The payment, refund and prescription paths are where bugs cost money and safety. Cover those first. |
| **No automated dependency scanning.** | Turn on Dependabot or equivalent. |
| **Session fixation on role switching is untested.** | Review if you let one human hold two roles. |

## If you are going to run this for real

1. **Delete the demo seeds.** Migrations `010_seed_physicians` and
   `018_seed_patients` create accounts with a published password. Remove them.
2. **Rotate every placeholder.** `JWT_SECRET`, `ADMIN_SECRET_KEY`,
   `INTERNAL_API_KEY`, and the pharmacy webhook token seeded in migration `022`,
   whose hash is public because it is in this repository.
3. **Keep `LIFEFILE_SUBMIT_ENABLED=false`** until you have watched a complete
   order build correctly in the database.
4. **Set `LOG_REQUESTS=false`.**
5. **Use TLS everywhere**, with automated renewal that you have actually tested
   by letting it run once.
6. **Get your BAAs signed** before the first real patient record exists, not
   after.

## Reporting a vulnerability

Open a GitHub issue for anything non-sensitive.

For a vulnerability that could expose patient data or allow privilege escalation,
please use GitHub's private vulnerability reporting on this repository rather
than opening a public issue, so there is time to fix it before it is known.

## Licence and liability

This software is provided under the MIT licence, which includes this clause in
capital letters for a reason:

> THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND.

It is not medical advice, not legal advice, and carries no guarantee of fitness
for clinical use. If you deploy it, the clinical and regulatory responsibility is
entirely yours.
