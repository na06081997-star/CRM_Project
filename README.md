# קהילה+ — CRM למתנ״סים

מערכת ניהול מלאה למתנ״ס: יומן הזמנות חכם, אישור בקשות מהפורטל, ניהול חדרים ותמחור, תשלומים ויתרות, משימות לצוות התפעול עם תזכורות, ושילוט דיגיטלי בזמן אמת.

> Hebrew-first (RTL), responsive (desktop / tablet / mobile), real-time over WebSockets.

![calendar mockup](docs/specs/calendar-week-mockup.jpeg)

## Modules

| Area | What it does |
| --- | --- |
| **לוח בקרה** | Today's schedule, live "happening now", pending requests, occupancy, revenue & balances, open tasks |
| **יומן הזמנות** | Google-Calendar-style **Year / Month / Week / Day** views + **by room** and **by coordinator** resource views. Filters: building, rooms, coordinator, booking type, status, "view as". Drag to create, drag to move (across days or rooms), resize, live conflict check, weekly recurrence, print |
| **הזמנות ובקשות** | Portal requests review: availability re-checked on approval, final price, internal notes, approve / reject with reason (requester notified). Full bookings table |
| **חדרים ואולמות** | Rooms per building, capacity, hourly rate, minimum hours, turnover buffer, equipment, rules, live status |
| **תשלומים** | Balances per booking, bank transfer / check / cash / credit card, CSV export, full audit log |
| **פורטל משתמש** | Search free rooms by date/time/capacity, free-slot suggestions, price estimate, submit & track requests live |
| **צוות תפעול** | Mobile app for cleaners/technicians: today's tasks, "התחלתי" / "בוצע" with note, recurring schedules, automatic reminders |
| **שילוט דיגיטלי** | Public lobby screen `/signage/<slug>`: each room's current activity, countdown, next event, upcoming list, rotating announcements with images — pushed live |

| **יומן ביקורת** | Super admin only: who did what and when, across the whole system. Filter by source (users / MCP / system), user or MCP token; actions done by an AI assistant carry an `MCP · <token>` badge |
| **גישת MCP** | Super admin only: connect AI assistants (Claude, ChatGPT…) to the CRM through MCP tokens. Each token acts as one user, from allowed IPs only — see [AI assistants (MCP)](#ai-assistants-mcp) |
| **התראות** | Settings card: turn each e-mail notification on or off (19 types: requests, bookings, payments, contracts, issues, tasks) and set reminder lead times |

Also: customers (with history & balances), coordinators workload, activities (חוגים), reports (by month / room / type / payment method), users & roles, settings, dark mode, Ctrl+K global search. On phones a bottom bar keeps the main pages one tap away; its raised **+** button opens the full menu and the quick actions.

## Roles

| Role | Home | Can |
| --- | --- | --- |
| **מנהל־על** (`super_admin`) | `/admin` | Everything, incl. users & permissions and system settings (buildings, equipment) |
| **מנהל מתנ״ס** (`admin`) | `/admin` | Approves / rejects every coordinator's and customer's request, global calendar, rooms & pricing, all payments, cancellations, staff tasks, signage |
| **רכז** (`coordinator`) | `/portal` | Full CRM workspace scoped to themselves: dashboard, availability calendar in every view (day / week / month / year / by room / by coordinator — others only show type + coordinator name, never customers, prices or notes), room search, 3-step request wizard with request number, own requests with approval, payment status and timeline, own activities, own payments, cancellation requests |
| **צוות** (`staff`) | `/staff` | Own tasks, "בוצע" with note, reminders |
| **משתמש** (`user`) | `/portal` | Same workspace for paid rentals; the calendar shows only free / busy |

A pending request never blocks a room; only approved bookings and maintenance blocks do. A cancellation request keeps the room blocked until the manager approves it. The public lobby screen (`/` → `/signage`) has a "כניסה למערכת" button; each user signs in with their own account and lands on their own area.

## Screenshots

| | |
| --- | --- |
| ![MCP tokens](docs/screenshots/mcp-tokens.png) | ![New MCP token](docs/screenshots/mcp-new-token.png) |
| **גישת MCP**: tokens with scope, user, allowed IPs and last use | New token: user, read-only or full, allowed IPs with "הוסף את ה-IP שלי", expiry |
| ![Audit journal](docs/screenshots/audit-journal.png) | ![Notification settings](docs/screenshots/notifications-settings.png) |
| **יומן ביקורת**: users, MCP tokens and the system in one feed | **התראות**: each e-mail switchable, with lead times |
| ![Contract e-mail](docs/screenshots/email-contract.png) | |
| Contract e-mail: client logo, brand colour, one-tap button, "מופעל על ידי קהילה+" | |

## AI assistants (MCP)

The CRM is an [MCP](https://modelcontextprotocol.io) server at `https://<domain>/mcp` (Streamable HTTP, stateless JSON-RPC; protocol versions 2024-11-05 to 2025-11-25). AI clients connect with `Authorization: Bearer crmmcp_…`.

- **Only the super admin** creates and revokes tokens (**גישת MCP**). The secret is shown once and only its SHA-256 is stored.
- A token **acts as the user it is assigned to** and inherits exactly that user's permissions: a coordinator's token can never approve a request. A role change or a disabled account applies at once.
- **Scope**: `read` (17 tools: dashboard, reports, requests and their analysis, bookings, availability, users, contracts, customers, rooms, payments, balances, tasks, audit) or `full` (31 tools: also approve / reject requests, create and cancel bookings, resolve cancellations, create coordinators, invite users, send a password-reset link by e-mail, enable / disable accounts, customers, payments, issues, tasks). `full` never adds rights the user does not have.
- **IP allowlist per token** (addresses or CIDR, up to 50; `/0` refused). Any other address gets `401` and an audit entry `denied_ip`.
- **Expiry** 30 / 90 / 365 days or none, browser `Origin` checked against `PUBLIC_URL`, 120 calls per minute, 1 MB bodies. An MCP token opens nothing in the regular `/api`.
- **Audited**: every tool call (arguments, errors) and every change it causes are tagged with the token in the audit journal.

## Audit journal

Every write is recorded in `audit_log` (actor, entity, action, data, time, MCP token if any). The **יומן ביקורת** page (super admin) lists it newest first with infinite scroll and filters. Other roles allowed to read the log never see MCP activity.

## E-mails

All e-mails share one RTL layout: the client's logo and name in the header, its brand colour, a large button for the main action (sign a contract, choose a password…) with the same link written out underneath, and a "מופעל על ידי קהילה+" footer. Links inside the text are clickable. The logo comes from **מיתוג הארגון** (a relative path is served from `PUBLIC_URL`).

## Branding: our product vs. the client

Two identities live side by side:

| | Who | Where it shows | How to change it |
| --- | --- | --- | --- |
| **Product** | קהילה+ (us) | small "מופעל על ידי" credit in the sidebars, login and signage footer; default favicon | `frontend/src/lib/brand.ts` (`PRODUCT`) + `APP_NAME` |
| **Client** | the matnas, e.g. מינהל קהילתי מעלה רמות | sidebar header, login hero, signage header, tab title & icon, optional brand colour for the whole UI | super admin → **הגדרות מערכת → מיתוג הארגון** (name, short name, full logo, square emblem, colour, contact), or `ORG_*` in `.env` for the first boot |

Each client runs its own deployment (own domain, database and files) from the same image, so data never mixes between matnasim. A new client = a new Dokploy app with its own `.env`. Its branding can be set either through `ORG_*` or later in the settings screen. Logos uploaded in the settings go to Garage S3. Demo logos live in `frontend/public/brand/clients/`.

## Architecture

```
Browser ─► Traefik ─► frontend (nginx: React SPA, proxies /api + /ws) ─► backend (Go)
                                                                          ├─► PostgreSQL 16
                                                                          ├─► Redis 7 (pub/sub for WebSocket fan-out)
                                                                          └─► Garage (S3 object storage)
```

Only Traefik publishes a port; the backend, database, Redis and Garage live on the private Docker network. Every container runs `read_only`, `no-new-privileges`, `cap_drop: ALL`, with healthchecks, log rotation and CPU / memory limits sized for a shared VPS.

| Layer | Stack |
| --- | --- |
| Frontend | React 18, TypeScript, Vite, Tailwind (RTL), TanStack Query, Zustand, date-fns (he) |
| Backend | Go 1.26, chi, pgx, gorilla/websocket, go-redis, minio-go — `cmd/` → `api` (handlers) → `service` (use cases) → `store` (repositories), pure rules in `domain` |
| Data | PostgreSQL with a `btree_gist` **exclusion constraint** that makes overlapping bookings impossible at the database level (buffer included) |
| Auth | Username/e-mail + password + 6-digit e-mail code, invitations by the super administrator (Hostinger SMTP), or a demo user picker. Session in an HttpOnly cookie with CSRF double submit; `Authorization: Bearer` for API clients; logout and "logout everywhere" |
| Database migrations | Plain SQL files embedded in the binary (`backend/internal/db/migrations/NNNN_name.sql`), applied automatically at start-up, each in its own transaction, recorded in `schema_migrations`, with an advisory lock so several replicas can start together. Forward-only |
| Contract signatures | Self-hosted OpenSign per environment (optional compose profile), signed PDFs archived in Garage — see [docs/opensign.md](docs/opensign.md) |
| Notifications | E-mail only (Hostinger SMTP); paid channels (SMS…) quoted per client — see [docs/notifications.md](docs/notifications.md) |

## Quick start (Docker)

```bash
cp .env.example .env        # then edit secrets
docker compose up -d --build
open http://localhost        # admin: login page → pick "מאיה שגיא"
open http://localhost/signage/lobby
```

In development the database is seeded with a realistic demo matnas (rooms, coordinators, weekly programs, rentals, payments, tasks, signage). Set `APP_ENV=production` to disable the demo login and seeding.

## Local development (without Docker)

```bash
# backend (needs PostgreSQL; Redis/Garage optional)
cd backend
DATABASE_URL=postgres://crm:crm@localhost:5432/crm?sslmode=disable \
JWT_SECRET=dev-secret-dev-secret-dev-secret-dev HTTP_ADDR=:8080 go run ./cmd/server

# frontend (proxies /api and /ws to :8080)
cd frontend && npm install && npm run dev   # http://localhost:5173
```

## Tests

```bash
cd backend  && go test ./...                                    # unit: conflicts, pricing, permissions, signage, auth, notify
cd backend  && TEST_DATABASE_URL=postgres://…/crm_test go test -tags integration ./internal/service/...
cd frontend && npm test && npm run lint && npm run build
```

CI (GitHub Actions) runs all of the above, `govulncheck` and `npm audit`, plus a full `docker compose` smoke test on every push and PR.

## Monitoring (Prometheus)

`https://<domain>/metrics` serves Prometheus metrics to the IPs listed in `METRICS_ALLOWED_IPS` (addresses or CIDR ranges); anyone else gets `404`, and without the variable the endpoint does not exist. Set `METRICS_TOKEN` too: on Dokploy's shared network, another stack's container could reach nginx directly and forge its address.

```yaml
scrape_configs:
  - job_name: crm-<client>
    scheme: https
    authorization: { credentials: <METRICS_TOKEN> }
    static_configs: [{ targets: ["crm.example.org"] }]
```

| Metric | What it tells |
| --- | --- |
| `crm_http_requests_total{method,route,status}` | Traffic and errors per API route (route pattern, e.g. `/api/bookings/{id}`) |
| `crm_http_request_duration_seconds{method,route}` | Latency histogram per route |
| `crm_db_pool_{acquired,idle,total,max}_conns` | PostgreSQL pool usage (max 10) |
| `crm_db_pool_empty_acquires_total`, `crm_db_pool_acquire_wait_seconds_total` | Requests that waited for a connection: the pool is too small |
| `crm_websocket_clients` | Open live connections (staff, portal, signage screens) |
| `go_*`, `process_*` | Go runtime (heap, GC, goroutines) and process CPU, memory, file descriptors |

## Git workflow & versioning

See [CONTRIBUTING.md](CONTRIBUTING.md): work happens on `feat/*` / `fix/*` branches merged into `develop`, `main` (production, deployed manually in Dokploy) only after the owner validates, commits follow **Conventional Commits**, and **release-please** turns them into semantic versions (`v0.2.0`, `v1.0.0`…) with a generated CHANGELOG.

## Docs

- [Authentication: password + e-mail code, invitations, recovery](docs/authentication.md)
- [Deploying on Dokploy](docs/deployment-dokploy.md)
- [Notifications & SMS options](docs/notifications.md)
- [Contract signatures with OpenSign](docs/opensign.md)
- [AI assistants (MCP)](#ai-assistants-mcp) and [audit journal](#audit-journal)
- Original specs: [docs/specs](docs/specs)
