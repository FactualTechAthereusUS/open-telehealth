# Quickstart

This guide assumes you have never run a backend before. Follow it top to bottom
and you will have the whole system running on your own computer in about fifteen
minutes, most of which is downloads.

You do not need to know Go. You do not need to know SQL. You will copy and paste
six commands.

---

## What you are about to run

A backend is a program that sits on a server and answers questions from apps and
websites. This one answers questions like "has this patient paid?", "which cases
is this doctor allowed to see?" and "send this prescription to the pharmacy".

It needs two things to run: the program itself, and a database to remember
things in. The instructions below start both at once using a tool called Docker,
so you never have to install or configure a database by hand.

---

## Step 1: install Docker

Docker is a program that runs other programs in a sealed box, so they cannot
conflict with anything else on your computer.

Go to **https://www.docker.com/products/docker-desktop/** and download Docker
Desktop for your operating system. Install it the normal way, then **open it**.
You will see a whale icon appear in your menu bar (Mac) or system tray
(Windows). Wait until it stops animating. That means Docker is ready.

To confirm, open your terminal (on Mac press Cmd+Space, type `Terminal`, press
Enter; on Windows open `PowerShell`) and run:

```bash
docker --version
```

If you see a version number, you are good. If you see "command not found",
Docker Desktop is not running yet.

---

## Step 2: download the code

```bash
git clone https://github.com/FactualTechAthereusUS/open-telehealth.git
```

If that fails with "git: command not found", install Git first from
**https://git-scm.com/downloads**, then run the command again.

Now move into the folder you just downloaded:

```bash
cd open-telehealth
```

Every command from here on assumes you are inside that folder.

---

## Step 3: create your settings file

The project ships with a template of every setting it understands, called
`.env.example`. You make your own copy of it called `.env`, and that copy is
where your real settings live. The `.env` file is deliberately ignored by Git so
you can never accidentally publish your passwords.

```bash
cp .env.example .env
```

On Windows PowerShell use `copy .env.example .env` instead.

---

## Step 4: set one password

Open the new `.env` file in any text editor. Find this line:

```
JWT_SECRET=replace-with-at-least-32-random-characters-before-running
```

Replace everything after the `=` with at least 32 random characters. Anything
works as long as it is long. This is the key the server uses to sign login
tokens, so if it is short or guessable, anyone can forge a login.

Need one generated for you? Run this and paste the output:

```bash
openssl rand -base64 48
```

Save the file. You can ignore every other setting for now. The system boots
without Stripe, without email and without a pharmacy. Those features simply stay
switched off until you fill them in, and
[CONFIGURATION.md](CONFIGURATION.md) explains each one when you are ready.

---

## Step 5: start everything

```bash
docker compose up
```

The first run takes a few minutes because Docker is downloading PostgreSQL and
compiling the Go code. You will see a lot of text scroll past. That is normal.

You are looking for these lines near the end:

```
PostgreSQL is ready.
Running database migrations...
Migrations complete.
WARNING: RESEND_API_KEY is not set — no email will be delivered.
Starting server on port 8080...
```

When you see that, it is running. Leave this terminal window open. Closing it
stops the server.

**That warning is expected and harmless.** You have not set up an email provider
yet, so the system tells you once that emails will not go out, then carries on.
Everything else works. [CONFIGURATION.md](CONFIGURATION.md) covers turning email
on when you want it.

---

## Step 6: check it works

Open a **second** terminal window, move into the same folder, and run:

```bash
curl http://localhost:8080/health
```

You should get a short JSON response back. That is the server telling you it is
alive and connected to its database.

Now try logging in as the demo physician:

```bash
curl -X POST http://localhost:8080/api/v1/auth/login -H "Content-Type: application/json" -d '{"email":"avery.stone@example.com","password":"DemoPassw0rd!"}'
```

You should get back a block of JSON containing an access token. That token is
what a real physician portal would store and send with every subsequent request.

**It works.** You are running a telehealth backend.

---

## Stopping and starting

To stop it, go back to the first terminal window and press `Ctrl+C`.

To start it again:

```bash
docker compose up
```

Your database survives restarts. To wipe it completely and start from a clean
slate:

```bash
docker compose down -v
```

The `-v` is what deletes the stored data. Without it, the data stays.

---

## The demo accounts

These are created by migrations `010` and `018`. Every one of them uses the
password `DemoPassw0rd!`.

| Role | Email | What they can do |
|---|---|---|
| Physician | `avery.stone@example.com` | See the case queue, approve or reject |
| Physician | `robin.hale@example.com` | Same |
| Patient | `patient@example.com` | See their case, subscription, shipments, messages |
| Patient | `dana@example.com` | Same |

There is no demo admin, because the first admin is meant to be created by you.
To make one, set `ADMIN_SECRET_KEY` in `.env` to a long random string, restart,
then call `POST /api/v1/auth/admin/signup` with that key in the request body.
This is deliberate: it means nobody can create an admin account on your system
without the key that only you hold.

**Delete migrations `010_seed_physicians` and `018_seed_patients` before you put
this anywhere real.** Shipping known passwords to production is how systems get
broken into.

---

## What to read next

- You want to understand what is actually happening → [ARCHITECTURE.md](ARCHITECTURE.md)
- You want to turn on payments or email → [CONFIGURATION.md](CONFIGURATION.md)
- You want to connect a real pharmacy → [PHARMACY.md](PHARMACY.md)
- You want this on a real server → [DEPLOYMENT.md](DEPLOYMENT.md)
- You are going to handle real patients → [SECURITY.md](../SECURITY.md), and read it properly

---

## When something goes wrong

**"port is already allocated"**
Something else on your computer is using port 5432 or 8080. Open `.env` and
change `HOST_DB_PORT` to `5433` and `SERVER_PORT` to `8081`, then try again.

**"Cannot connect to the Docker daemon"**
Docker Desktop is not running. Open the app and wait for the whale to settle.

**The server starts, then immediately exits**
Scroll up in the output. The real error is almost always a missing or too-short
`JWT_SECRET`, or a `.env` file that was never created in step 3.

**Migrations fail with "Dirty database version"**
A migration was interrupted halfway. Wipe and restart:
`docker compose down -v` then `docker compose up`.

**Everything looks fine but `curl` says "connection refused"**
Give it another thirty seconds. On the first run the server waits for PostgreSQL
to finish initialising before it starts listening.
