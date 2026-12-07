# Matinee

Matinee is a theatre seat booking app. You pick a theatre, a show and seats on a seat map, the seats are held for 5 minutes while you confirm, and you find or cancel bookings by phone number; an open admin page adds shows.
It is a Go API, a PostgreSQL database and a React (Vite) front end, started together with one Docker Compose command.

## Run

You need Docker with Compose (the `docker compose` command). Nothing else has to be set up: every setting has a default, so no `.env` file is needed.

```bash
docker compose up --build
```

This builds the backend and frontend images and starts three services. The first build downloads the base images, the Go modules and the npm packages.

| Service | What it is | Port on your machine |
|---|---|---|
| `db` | PostgreSQL 18. Its data is kept in the Docker volume `db-data`. | none, only the backend talks to it |
| `backend` | The Go API | 8080 |
| `frontend` | nginx with the built React app. It passes every `/api/` request on to the backend. | 5173 |

They start in this order:

1. `db`. Its health check (`pg_isready`) runs every 3 seconds.
2. `backend`, once that check passes. It connects to the database (up to 30 attempts), checks `APP_TIMEZONE`, creates the tables if they do not exist yet, adds the demo data if the database has no theatres yet, and then listens on port 8080.
3. `frontend`, once the backend container has started.

The app is ready when the backend log shows `INFO server listening address=:8080` and the health check answers `{"status":"ok","database":"ok"}`:

```bash
curl http://localhost:8080/api/health
```

On the first start the backend also logs `migration applied`, `demo data seeded` and `demo bookings made`. On later starts it logs `database schema is already up to date` and `seed skipped: the database already has theatres`, and the data from before is still there.

To run in the background, use `docker compose up --build -d` and read the backend log with `docker compose logs -f backend`. To stop, press Ctrl+C, or run `docker compose down` when it runs in the background. Both keep the data.

## URLs

| What | URL |
|---|---|
| The app | http://localhost:5173 |
| Admin page | http://localhost:5173/admin, or the **Admin** link in the footer of every page |
| My bookings | http://localhost:5173/my-bookings |
| API | http://localhost:8080/api/..., for example http://localhost:8080/api/theatres. Every route starts with `/api/`, so http://localhost:8080 on its own answers 404 |
| API health check | http://localhost:8080/api/health |

There is no login. A booking carries a name and a phone number, and the admin page is open, as the assignment allows. The two ports can be changed with `FRONTEND_PORT` and `BACKEND_PORT` (see [Configuration](#configuration)). The browser reaches the API through the app's own address: nginx passes http://localhost:5173/api/... on to the backend.

### API routes

The routes below answer in JSON, except the 204 of `DELETE /api/holds/{holdId}`, which has no body. Apart from the health check, an error answer has the form `{"error":{"code":"SEATS_UNAVAILABLE","message":"..."}}` and one of these status codes: 400 (malformed request), 404 (not found), 405 (method not allowed), 409 (conflict, for example a seat that is taken or a show that has started), 410 (a hold that expired or was released), 422 (invalid values) or 500. Some errors carry more: the taken seats (`seats`), the wrong fields (`fields`) or the overlapping show (`overlaps`).

| Method and path | What it does |
|---|---|
| `GET /api/health` | 200 when the API can reach the database, 503 when it cannot |
| `GET /api/theatres` | Every theatre, with its seat count, layout and next show |
| `GET /api/theatres/{id}` | One theatre |
| `GET /api/theatres/{id}/shows` | The theatre's shows from the start of today, for 7 days, with their free seats |
| `GET /api/shows/{id}` | The seat map: every seat with its status, the counts, the hold length and the seat limit |
| `POST /api/shows/{id}/holds` | Hold seats. Body `{"seat_ids":[1,2]}`. 201 with the hold |
| `GET /api/holds/{holdId}` | One hold, with its status: `active`, `expired`, `released` or `confirmed` |
| `DELETE /api/holds/{holdId}` | Release a hold. 204 |
| `POST /api/bookings` | Confirm a hold. Body `{"hold_id":"...","customer_name":"...","phone":"..."}`. 201 with the booking, or 200 with the same booking when that hold was confirmed before |
| `GET /api/bookings?phone=9876543210` | The bookings of a phone number, newest first, at most 50 |
| `GET /api/bookings/{reference}` | One booking, with the phone number masked |
| `POST /api/bookings/{reference}/cancel` | Cancel a booking. Body `{"phone":"..."}`. 200 with the cancelled booking |
| `GET /api/admin/shows?theatre_id={id}` | Every show of one theatre, past ones included. Without `theatre_id`: every show of every theatre |
| `POST /api/admin/shows` | Add a show. Body `{"theatre_id":3,"movie_title":"...","starts_at":"2030-01-15T18:30:00+05:30","duration_minutes":150}`. 201 with the show |

For a new show, `starts_at` is an RFC 3339 time with its offset and must be in the future, and `duration_minutes` is 30 to 300. A show that overlaps another show of the same theatre gets 409.

## Try the demo data

The demo data has three theatres for 7 days: Lakeside Cinema (100 seats) and Hilltop Talkies (88 seats) with shows at 10:00 AM, 1:15 PM, 4:30 PM and 7:45 PM, and Studio 24 (24 seats) with one show a day at 1:15 PM. It is made on the first start, so "today" and "tomorrow" below count from that day. The app shows every time in India time (IST); the database stores UTC.

- **Book seats.** Open http://localhost:5173, choose a theatre, a day and a showtime, click seats and press **Hold seats and continue**. Enter a name and a 10-digit Indian mobile number (it starts with 6, 7, 8 or 9) and press **Confirm booking**. The ticket shows a reference such as `BK-7Q4X2M`.
- **My bookings.** Enter `9876543210` (Asha Nair) and press **Find bookings**. It lists two confirmed bookings, Lakeside Cinema seats E5 and E6 (the day after tomorrow, 7:45 PM) and Hilltop Talkies seats D6, D7 and D8 (four days from today, 1:15 PM), and one cancelled booking, Studio 24 seats B3 and B4 (three days from today, 1:15 PM). **Cancel booking** on a confirmed one makes its seats free again at once.
- **Sold out.** Studio 24, tomorrow, 1:15 PM says "Sold out": the demo guest (`9000000001`) has booked all 24 seats, 4 per booking, and cancelling one of those bookings on My bookings frees 4 seats. A sold-out showtime cannot be opened from the theatre page. To see its seat map, choose Studio 24 under Theatre on the Admin page and click the show's title in the table, where it shows 0 / 24.
- **Filling fast.** Lakeside Cinema, tomorrow, 7:45 PM says "Filling fast · 15 left".
- **A show that has started.** On a theatre's **Today** tab, every showtime whose start time has passed says "Started" and cannot be opened. Before 10:00 AM no show has started yet, so make one: on the Admin page add a show to Studio 24 for today that starts two minutes from now and lasts 30 minutes. Once it has started, its showtime says "Started", and its seat map, opened from its title on the Admin page, says "This show has started — booking is closed."
- **A seat held by someone else.** The demo data has no holds, so make one. Open an upcoming show, select seats and press **Hold seats and continue**. Open the same show in a private window or another browser: those seats are striped, which the legend calls "Held", and the tooltip on one says "Held by another customer — may free up in a few minutes". The seat map refreshes every 4 seconds.
- **Holds of 30 seconds.** `docker-compose.yml` passes `HOLD_SECONDS` (default 300) to the backend. Stop the app (Ctrl+C, or `docker compose down` if it runs in the background) and start it again with:

  ```bash
  HOLD_SECONDS=30 docker compose up --build
  ```

  On a window at least 1024 px wide, the seat page then says "We'll hold your seats for 30 seconds while you confirm." The countdown on the checkout page starts at 0:30, and when it reaches 0:00, a "Time's up" dialog says "Your seats were released." No background job runs: a hold whose time is up counts as free seats from that moment. Start again without the variable to go back to 5 minutes. The data stays.

## Run the tests

### Backend tests

```bash
docker compose -f docker-compose.test.yml run --rm tests
docker compose -f docker-compose.test.yml down -v
```

The first command starts a PostgreSQL 18 that keeps its data in memory, and runs `go test -race -count=1 ./...` in a `golang:1.27` container. Each package with tests should end in `ok`. The second command stops the test database and deletes the test volumes (the Go module and build caches). The tests have their own Compose project, `matinee-test`, so neither command touches the app's data.

The tests check the booking rules and the database constraints against a real PostgreSQL, and the HTTP error answers. The concurrency tests include 60 users holding the same seat at once, 24 overlapping requests that list their seats in opposite orders (40 rounds), 12 confirms of one hold, 8 cancels of one booking, 16 admins adding a show in the same slot (20 rounds), and 40 workers doing 120 random operations each on one show.

With Go 1.27 on your machine, `cd backend && go test ./...` runs only the tests that need no database. The others are skipped, because `TEST_DATABASE_URL` is not set.

### Smoke test of the running API

With the app running:

```bash
bash backend/scripts/smoke.sh
```

It sends real requests to http://localhost:8080 and prints one row per check: PASS, FAIL or SKIP, an edge-case number (E1 to E57, numbered as in [DECISIONS.md](DECISIONS.md), or API for a rule of the API that is not an edge case) and what it checks. The last line counts the rows. It exits with 1 when a row fails and with 2 when nothing answers. For another address, pass it as the first argument: `bash backend/scripts/smoke.sh http://localhost:9090`. It needs bash, curl, grep, sed, tr, date, mktemp, sleep and rm.

It needs one theatre and nothing else from the demo data. It adds its own shows, called "Smoke test" and a number, on a random day centuries ahead, and books seats with random phone numbers. These stay in the database, so the Admin page lists them.

Some rows are skipped by default:

- **Expired holds** (E10 to E12, and E17). These rows run only when a hold lasts 10 seconds or less:

  ```bash
  HOLD_SECONDS=5 docker compose up --build -d backend
  bash backend/scripts/smoke.sh
  docker compose up --build -d backend
  ```

  The last command goes back to 5-minute holds. If the app's page then says it can't reach the server, run `docker compose restart frontend` (see [Troubleshooting](#troubleshooting)).
- **A show that has started** (E21, E22 and E40). These rows run only with `SMOKE_STARTED_SHOW=1`:

  ```bash
  SMOKE_STARTED_SHOW=1 bash backend/scripts/smoke.sh
  ```

  The script adds a 30-minute show that starts 8 seconds later, waits until it has started and checks what is refused. That show stays in today's list of its theatre. These rows are also skipped when no theatre has a free half hour from now; with the demo data, that is the case from about 12:45 PM to 3:45 PM IST. One of these rows, confirming a hold after the start, needs holds longer than 15 seconds, so run this group with the default hold length.
- **A database failure** (E51). This row is always skipped: it cannot be caused from outside.

### Frontend checks

These need Node.js 22.22 or later.

```bash
cd frontend
npm ci
npm run build   # type-check with tsc -b, then the production build into dist/
npm run lint    # oxlint
```

Without Node.js on your machine, `docker compose build frontend` runs the same `npm run build` while it builds the image.

## Reset the data

```bash
docker compose down -v
docker compose up --build
```

`docker compose down -v` removes the app's containers and network and deletes the volume `db-data`, which holds the whole database: theatres, seats, shows, holds and bookings, including the shows added on the Admin page or by the smoke test. The built images stay. The next `docker compose up --build` creates the tables again and adds new demo data, with a week that starts on that day.

`docker compose down` without `-v` keeps the data.

## Look inside the database

The database has no port on your machine. Open `psql` inside its container:

```bash
docker compose exec db psql -U matinee -d matinee
```

`matinee` is the default of `POSTGRES_USER` and `POSTGRES_DB`; use your own values if you changed them. The tables are `theatres`, `seats`, `shows`, `show_seats` (one row per seat per show), `holds`, `bookings` and `booking_seats`; `goose_db_version` records the migrations that ran. The view `show_seat_status` gives each seat's status right now. `\d show_seats` shows one table with its constraints.

Three read-only queries:

```sql
-- Free, held and booked seats of the next 10 shows. They are read through the
-- view, so a seat whose hold has run out already counts as available.
SELECT sh.id, t.name AS theatre, sh.movie_title,
       sh.starts_at AT TIME ZONE 'Asia/Kolkata' AS starts_ist,
       count(*) FILTER (WHERE st.status = 'available') AS available,
       count(*) FILTER (WHERE st.status = 'held') AS held,
       count(*) FILTER (WHERE st.status = 'booked') AS booked
FROM shows sh
JOIN theatres t ON t.id = sh.theatre_id
JOIN show_seat_status st ON st.show_id = sh.id
WHERE sh.starts_at > now()
GROUP BY sh.id, t.name
ORDER BY sh.starts_at
LIMIT 10;

-- Holds that are still running.
SELECT id, show_id, seat_count, expires_at
FROM holds
WHERE status = 'active' AND expires_at > now();

-- The demo customer's bookings and their seats.
SELECT b.reference, b.status,
       string_agg(s.row_label || s.seat_number, ' ' ORDER BY s.grid_row, s.grid_col) AS seats
FROM bookings b
JOIN booking_seats bs ON bs.booking_id = b.id
JOIN seats s ON s.id = bs.seat_id
WHERE b.phone = '9876543210'
GROUP BY b.id
ORDER BY b.created_at;
```

To run one query without opening `psql`:

```bash
docker compose exec db psql -U matinee -d matinee -c "SELECT reference, status, phone FROM bookings ORDER BY created_at DESC LIMIT 5;"
```

## Configuration

Every setting has a default in `docker-compose.yml`. To change one, put it in front of the command:

```bash
HOLD_SECONDS=30 docker compose up --build
```

or copy `.env.example` to `.env` and change the value there. Docker Compose reads `.env` from the project folder, and git ignores it.

| Variable | Default | Effect |
|---|---|---|
| `FRONTEND_PORT` | `5173` | Port of the web app on your machine |
| `BACKEND_PORT` | `8080` | Port of the API on your machine |
| `HOLD_SECONDS` | `300` | How long a hold keeps its seats, in seconds |
| `MAX_SEATS_PER_BOOKING` | `10` | The most seats in one hold, and so in one booking |
| `APP_TIMEZONE` | `Asia/Kolkata` | Where "today" begins (the 7-day show lists, the demo week) and the clock time of the demo shows. PostgreSQL must know the name |
| `SEED_DEMO_DATA` | `true` | Add the demo theatres, shows and bookings when the database has no theatres |
| `POSTGRES_USER` | `matinee` | Database user: the database is created with it and the API connects with it |
| `POSTGRES_PASSWORD` | `matinee` | Database password, a default for local use and not a secret |
| `POSTGRES_DB` | `matinee` | Database name |

- `HOLD_SECONDS` and `MAX_SEATS_PER_BOOKING` must be whole numbers above 0. `SEED_DEMO_DATA` must be `true` or `false` (`1`, `0`, `t` and `f` work too). Any other value stops the API at start-up with a message that names the variable. A time zone that PostgreSQL does not know stops it too.
- The page reads the hold length and the seat limit from the API, so a change needs no frontend rebuild.
- The web app always shows and accepts India time. It does not read `APP_TIMEZONE`.
- With `SEED_DEMO_DATA=false` on an empty database the app has no theatres, and the API cannot create one.
- PostgreSQL reads the three `POSTGRES_` values only when it first creates the database. To change them later, delete the data with `docker compose down -v`. Use letters and digits only: the values are placed inside a connection URL.
- The API also reads `DATABASE_URL` and `HTTP_PORT`. `docker-compose.yml` sets both: the URL from the `POSTGRES_` values, and the port to 8080 inside the container. Their own defaults, `postgres://matinee:matinee@localhost:5432/matinee?sslmode=disable` and `8080`, apply only when the API runs without Docker.
- The tests use two more: `TEST_DATABASE_URL`, which `docker-compose.test.yml` sets, and `SMOKE_STARTED_SHOW` for the smoke test.

## Project layout

```
.
├── docker-compose.yml          the app: db, backend, frontend
├── docker-compose.test.yml     the backend tests with a throwaway PostgreSQL
├── .env.example                every setting with its default
├── DECISIONS.md                design decisions, edge cases, known gaps
├── backend/                    Go API
│   ├── Dockerfile              builds the binary with Go 1.27, runs it in Alpine as a non-root user
│   ├── cmd/server/             main.go: settings, database, migrations, demo data, HTTP server, shutdown
│   ├── internal/booking/       the booking rules (hold, confirm, release, cancel, add a show), the reads, their SQL, the tests
│   ├── internal/httpapi/       routes and handlers: read the request, call booking, write JSON; error codes to status codes
│   ├── internal/database/      connection pool with retries, migrations, the time zone check
│   ├── internal/config/        environment variables and their defaults
│   ├── internal/seed/          demo theatres, shows and bookings for an empty database
│   ├── migrations/             00001_init.sql: tables, constraints, indexes, the view show_seat_status
│   └── scripts/smoke.sh        smoke test of the running API
└── frontend/                   React, TypeScript, Vite, Tailwind CSS, TanStack Query
    ├── Dockerfile              builds the app with Node 26, serves it with nginx
    ├── nginx.conf              serves the app and passes /api/ on to the backend
    └── src/
        ├── api/                HTTP client, one query hook per endpoint, API types
        ├── pages/              one component per screen
        ├── components/         theatre and show lists, seat map, checkout, ticket, bookings, admin, shared parts
        └── lib/                every user-facing error text (messages.ts), India time, phone numbers, browser storage
```

## Troubleshooting

**Port 5173 or 8080 is already in use.** `docker compose up` stops with an error about that port, for example when a Vite dev server already uses 5173. Choose other ports in a `.env` file:

```bash
cp .env.example .env
```

In `.env`, set for example `FRONTEND_PORT=3000` and `BACKEND_PORT=9090`, then run `docker compose up --build`. The app is then at http://localhost:3000 and the API at http://localhost:9090/api/. Only the ports on your machine change; inside Docker the services keep their own ports. The smoke test then needs the new address: `bash backend/scripts/smoke.sh http://localhost:9090`.

**The page says "Can't reach the server. Check your connection."**

- Right after `docker compose up`: the API is not listening yet. Wait for `server listening` in the backend log, then press **Retry** or reload the page.
- After only the backend container was created again, for example with `HOLD_SECONDS=5 docker compose up --build -d backend`: nginx in the frontend container looks up the backend's address once, when it starts. Run `docker compose restart frontend`.
- If the backend has stopped, `docker compose ps` no longer lists it as running, and `docker compose logs backend` says why (see the next two points).

**The backend stops at start-up.** Its log ends with `server stopped with an error` and the cause, for example:

- `HOLD_SECONDS must be a whole number`, `MAX_SEATS_PER_BOOKING must be greater than 0` or `SEED_DEMO_DATA must be true or false`: fix the value in `.env` or in the command.
- `APP_TIMEZONE: PostgreSQL does not know the time zone`: use a name that PostgreSQL knows, such as `Asia/Kolkata`.
- `database did not answer after 30 attempts`: see the next point.

**The backend keeps logging `database is not answering yet` after `POSTGRES_USER`, `POSTGRES_PASSWORD` or `POSTGRES_DB` was changed.** PostgreSQL keeps the values it was first created with. Put the old values back, or delete the data with `docker compose down -v` and start again.

**Some days say "No shows on this day." and some demo bookings are under Past.** The demo week starts on the day the database was first created; about a week after that, every theatre says "No upcoming shows". [Reset the data](#reset-the-data) to get a week that starts today.

**The examples under [Try the demo data](#try-the-demo-data) are missing: no "Sold out" show, no "Filling fast" show, no bookings for `9876543210`.** The demo bookings are made once, right after the demo data. If the first start was stopped after `demo data seeded` and before `demo bookings made`, later starts skip the seed because the theatres are already there. [Reset the data](#reset-the-data).

**To see what the API is doing,** run `docker compose logs -f backend`. It prints a `request` line for every request (method, path, status, duration) and the cause of every 500 (`request failed`, or `handler panicked` when a handler panics).

---

The design decisions, the database schema, the edge cases and the known gaps are in [DECISIONS.md](DECISIONS.md).
