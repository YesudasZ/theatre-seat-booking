# Decisions

## (a) Questions I had and the assumptions I made

I replied to the assignment email to confirm I was taking the task, but I did not send any clarifying questions within the 48 hours. I should have. Instead I made the assumptions below and built them so each one is easy to change.

- **Show length:** the brief gives no duration, and one screen means two shows can't overlap. Every show gets an end time (150 minutes by default, 30–300 when an admin creates it). The app refuses an overlapping show after locking the theatre's row, and a database constraint is the backstop.
- **Booking goes through a hold:** "Hold seats and continue" holds the seats for 5 minutes, and "Confirm booking" turns the hold into a booking. Other users see held seats as unavailable. A hold that runs out frees the seats on its own, without a background job.
- **Maximum 10 seats per booking**, configurable.
- **Cancelling:** the whole booking only, and only until the show starts.
- **No login:** "My bookings" looks up bookings by phone number, as the brief suggests. Cancelling needs the booking reference and the same phone number; a wrong phone gets the same answer as an unknown reference.
- **Phone numbers:** Indian 10-digit mobiles. `+91 98765 43210`, `098765…` and similar are normalised to `9876543210`.
- **Time zone:** times are shown and entered in IST and stored in UTC.
- **Seat map:** while its tab is visible, it refreshes every 4 seconds. The server re-checks every seat on each request, so an out-of-date map can't cause a double booking.
- **Shows** can't be edited or deleted. Theatres and their layouts come from seed data.

## (b) My database schema and why I chose it

The database is PostgreSQL 18. Every point in time is a `timestamptz` column, stored in UTC; the web app shows and accepts India time (IST, Asia/Kolkata). The Go code talks to the database in plain SQL through pgx (`github.com/jackc/pgx/v5`): no ORM, no query builder, no generated code, and every value is sent as a `$1`-style parameter. The SQL of the booking rules and of the pages' reads is in `backend/internal/booking`. Outside it, the demo seed (`backend/internal/seed`) checks whether the database already has theatres, inserts its theatres, seats, shows and `show_seats` rows, and looks up the shows and seats of its demo bookings, with SQL of its own; it makes the demo bookings themselves through the booking service. Start-up checks `APP_TIMEZONE` with `SELECT now() AT TIME ZONE $1` (`backend/internal/database/timezone.go:21`).

The schema is one migration file, `backend/migrations/00001_init.sql`. It is compiled into the binary (`backend/migrations/embed.go:13-14`), and the API applies it with goose when it starts, before the demo data is seeded (`backend/cmd/server/main.go:78`, `backend/internal/database/migrate.go:39-47`). goose records each file it has run in its own table, `goose_db_version`, so a restart does not run it again. The database tests apply the same file to a throwaway database (`backend/internal/booking/testhelpers_test.go:50`).

In the rest of this section, a file named without a folder is in `backend/internal/booking`, and a bare line number is a line of `00001_init.sql`.

### Tables

| Table | One row is | Main columns |
|---|---|---|
| `theatres` | a theatre. Each theatre has one screen with a fixed layout. | `id`, `name` (unique), `location` |
| `seats` | one physical seat of a theatre's screen | `theatre_id`; `row_label` and `seat_number`, what people read ("A5"); `grid_row` and `grid_col`, where the seat is drawn (a skipped column is an aisle) |
| `shows` | one screening of a movie in a theatre | `theatre_id`, `movie_title`, `starts_at`, `ends_at` (the start plus the show's length, stored so that overlaps can be refused) |
| `holds` | one customer's claim on some seats of one show, for a fixed time (`HOLD_SECONDS`, 300 seconds by default) | `id` (a random UUID), `show_id`, `seat_count`, `status` (`active`, `confirmed` or `released`), `expires_at` |
| `bookings` | a confirmed booking. A booking is never deleted; cancelling changes its status. | `reference` ("BK-7Q4X2M"), `show_id`, `hold_id`, `customer_name`, `phone` (10 digits), `status` (`confirmed` or `cancelled`), `cancelled_at` |
| `show_seats` | one seat in one show, with its stored state (the view `show_seat_status` gives the state right now). The rows are created with the show, one for each seat of the theatre. | `show_id`, `seat_id`, `status` (`available`, `held` or `booked`), `hold_id`, `held_until`, `booking_id` |
| `booking_seats` | one seat of one booking, kept after cancelling as history | `booking_id`, `show_id`, `seat_id`, `active` |

Why this shape:

- The state of one seat in one show is one row of `show_seats`. Holding, confirming, releasing and cancelling all lock and change these rows, so whether a seat can be taken is decided on one row per seat.
- `holds` has no `expired` status. A hold has run out when `expires_at <= now()`; nothing happens at that moment, so nothing is written (lines 54-56). `show_seats.held_until` is a copy of the hold's `expires_at`, written once with the hold, so a seat alone tells whether its hold is still live (line 92, `holds.go:106-107`).
- A repeated confirm returns the booking it already made: it locks the hold row, sees the status `confirmed`, and looks the booking up by `hold_id` (`bookings.go:84-104`). `bookings.hold_id` is unique, so a hold becomes at most one booking.
- Nothing is deleted. A cancelled booking keeps its row (`status = 'cancelled'`, `cancelled_at`) and its `booking_seats` rows (`active = false`), so "My bookings" still lists it with its seats (lines 67, 105-107).

### Constraints and indexes

The migration names `shows_no_overlap`, `show_seats_status_matches_owner` and the three indexes. Every other constraint has the name PostgreSQL gives it: `table_pkey`, `table_column_key`, `table_column_fkey`, `table_column_check`, and `table_check` for a CHECK on two columns. Every column is NOT NULL except `show_seats.hold_id`, `show_seats.held_until`, `show_seats.booking_id` and `bookings.cancelled_at`, which stay empty while they do not apply.

| Name | Rule | Why it is there | Line |
|---|---|---|---|
| `theatres_pkey`, `seats_pkey`, `shows_pkey`, `bookings_pkey` | `id` is the primary key, a generated `BIGINT` | Identifies a row; the foreign keys point at it. | 12, 23, 37, 69 |
| `holds_pkey` | `holds.id` is the primary key, a random UUID (`gen_random_uuid()`) | Identifies a hold; the checkout page's address carries it. | 58 |
| `show_seats_pkey` | primary key (`show_id`, `seat_id`) | A seat exists once per show. Every query on `show_seats` filters by `show_id`, the first column of this key, and a show has on the order of 100 seats (100 in the largest demo hall), so the rest of each filter, on `hold_id` or `booking_id` for example, is checked only on that show's rows. The table needs no other index (lines 102-103). | 94 |
| `booking_seats_pkey` | primary key (`booking_id`, `seat_id`) | A booking contains a seat once. | 113 |
| `theatres_name_key` | `theatres.name` is unique | Two theatres cannot have the same name. | 13 |
| `seats_theatre_id_row_label_seat_number_key` | unique (`theatre_id`, `row_label`, `seat_number`) | "A5" exists once per theatre. | 29 |
| `seats_theatre_id_grid_row_grid_col_key` | unique (`theatre_id`, `grid_row`, `grid_col`) | Two seats cannot share one cell of the drawing. | 30 |
| `bookings_reference_key` | `bookings.reference` is unique | A reference names one booking. A new random reference that is already taken returns no row (`ON CONFLICT (reference) DO NOTHING`), and another one is tried (`bookings.go:191-203`). | 70 |
| `bookings_hold_id_key` | `bookings.hold_id` is unique | One booking per hold: confirming a hold again returns the booking it already made (`bookings.go:96-104`). | 72 |
| `booking_seats_one_active_per_seat` | unique index on `booking_seats (show_id, seat_id) WHERE active` | Two active bookings can never contain the same seat of a show. Cancelling sets `active = false`, which takes the rows out of the index, so the seat can be booked again (`bookings.go:308-310`). | 118-119 |
| `shows_no_overlap` | `EXCLUDE USING gist (theatre_id WITH =, tstzrange(starts_at, ends_at) WITH &&)` | A theatre has one screen, so two of its shows cannot overlap in time. A range includes its start and not its end, so a show may start exactly when the previous one ends. The `btree_gist` extension (line 6) lets this index compare `theatre_id` with `=`. | 46-49 |
| `show_seats_status_matches_owner` | `available`: no `hold_id`, `held_until` or `booking_id`. `held`: `hold_id` and `held_until` set, no `booking_id`. `booked`: `booking_id` set, no `hold_id` or `held_until`. | The status and the owner columns never disagree: a seat cannot be held and booked at once, or booked without a booking. | 96-100 |
| `theatres_name_check`, `theatres_location_check` | `btrim(name) <> ''`, `btrim(location) <> ''` | NOT NULL still accepts an empty text, or one made only of spaces. | 13, 14 |
| `seats_row_label_check` | `row_label ~ '^[A-Z]{1,2}$'` | A row is one or two capital letters. | 25 |
| `seats_seat_number_check` | `seat_number BETWEEN 1 AND 99` | A seat number has one or two digits. | 26 |
| `seats_grid_row_check`, `seats_grid_col_check` | `grid_row > 0`, `grid_col > 0` | Places in the drawing count from 1. | 27, 28 |
| `shows_movie_title_check` | `char_length(btrim(movie_title)) BETWEEN 1 AND 120` | The rule the API checks first (`validate.go:127-135`), counted in characters in both places. | 39 |
| `shows_check` | `ends_at > starts_at` | A show ends after it starts. | 43 |
| `holds_seat_count_check` | `seat_count > 0` | The number of seats the hold was made for. A confirm must still find all of them (`bookings.go:131-138`). | 60 |
| `holds_status_check` | `status IN ('active', 'confirmed', 'released')` | No `expired`: expiry is worked out from `expires_at` and `now()`. | 61-62 |
| `bookings_customer_name_check` | `char_length(btrim(customer_name)) BETWEEN 2 AND 80` | The rule of `ValidateName` (`validate.go:47-68`), counted in characters in both places. | 73 |
| `bookings_phone_check` | `phone ~ '^[6-9][0-9]{9}$'` | A 10-digit Indian mobile number, the form `NormalisePhone` stores. It uses the same pattern (`validate.go:34-38`), so a number the API accepts is never refused here. | 74 |
| `bookings_status_check` | `status IN ('confirmed', 'cancelled')` | The two states of a booking. | 75 |
| `bookings_check` | `(status = 'cancelled') = (cancelled_at IS NOT NULL)` | The status and the time of cancelling never disagree. | 80 |
| `show_seats_status_check` | `status IN ('available', 'held', 'booked')` | The three states of a seat in a show. | 90 |
| `seats_theatre_id_fkey`, `shows_theatre_id_fkey`, `holds_show_id_fkey`, `bookings_show_id_fkey`, `bookings_hold_id_fkey`, `show_seats_show_id_fkey`, `show_seats_seat_id_fkey`, `show_seats_hold_id_fkey`, `show_seats_booking_id_fkey`, `booking_seats_booking_id_fkey` | foreign keys (`REFERENCES`) | A row can only point at a row that exists. | 24, 38, 59, 71, 72, 88, 89, 91, 93, 109 |
| `booking_seats_show_id_seat_id_fkey` | (`show_id`, `seat_id`) references `show_seats` | The pair must be a row of `show_seats`: a seat of an existing show. No constraint makes that show the booking's own `show_id`; the code does, by copying the rows of the booking's show (`bookings.go:164-168`). | 116 |
| `shows_theatre_starts_idx` | index on `shows (theatre_id, starts_at)` | The shows of a theatre in time order, the query behind the show list (`showsOfTheatreSQL`, `queries.go:274-283`). | 52 |
| `bookings_phone_idx` | index on `bookings (phone, created_at DESC)` | "My bookings": the bookings of a phone number, newest first (`bookingsByPhoneSQL`, `queries.go:553-569`). | 83 |

### The view `show_seat_status`

`show_seat_status` (lines 123-129) has one row for each seat of each show, with the seat's status right now: a seat stored as `held` whose `held_until <= now()` reads as `available`, and every other seat reads as stored (line 126). This is lazy expiry. Nothing runs when a hold ends: there is no background job and no clean-up, and the stored row keeps saying `held` until the next write to that seat. A new hold treats such a seat as free (`holds.go:112`).

These reads go through the view:

- the show list of a theatre, which counts the free seats of each show (`showsOfTheatreSQL`, `queries.go:274-283`);
- the seat map (`seatsOfShow`, `queries.go:331-340`);
- the admin show list (`adminShowsSQL`, `queries.go:632-642`);
- the seed, when it picks free seats for its demo bookings (`backend/internal/seed/bookings.go:137`).

The seats of one hold are read from the tables instead, because the view has no `hold_id` column (`queries.go:457-459`). A hold is reported as `expired` by the same rule, `expires_at <= now()` (`queries.go:425-427`). Writes do not read the view: they apply the rule inside their own transaction (`holds.go:112`, `bookings.go:85`).

### How double booking is prevented

**1. One transaction per write.** Every write begins a transaction, defers a rollback, and commits at the end. An error or an early return undoes everything, so no write leaves half of its changes behind.

| Write | Begin and deferred rollback | Commit |
|---|---|---|
| hold seats | `holds.go:35-40` | `holds.go:125` |
| release a hold | `holds.go:146-151` | `holds.go:209` |
| confirm a hold | `bookings.go:68-73` | `bookings.go:178` |
| cancel a booking | `bookings.go:241-246` | `bookings.go:321` |
| create a show | `shows.go:43-48` | `shows.go:111` |

**2. The same lock order everywhere.** A write that has a parent row (a hold, a booking or a theatre) locks it first. A write that changes existing `show_seats` rows locks them next, with `ORDER BY seat_id ... FOR UPDATE`.

| Write | Parent row, locked first | Then the seats |
|---|---|---|
| hold seats | none: the hold does not exist yet. It is inserted after the seats are locked (`holds.go:93-98`). | the requested seats (`holds.go:56-67`) |
| confirm a hold | the hold (`bookings.go:84-88`) | the seats of the hold (`bookings.go:118-122`) |
| release a hold | the hold (`holds.go:158`) | the seats of the hold (`holds.go:175-179`) |
| cancel a booking | the booking (`bookings.go:253-256`) | the seats of the booking (`bookings.go:281-285`) |
| create a show | the theatre (`shows.go:56`) | none to lock: the show's rows are new (`shows.go:103-106`) |

This order is why the writes cannot deadlock (`service.go:5-9`). A deadlock needs two transactions that each wait for a row the other has locked. A transaction that has a parent row locks it before any seat, and two transactions that want the same parent run one after the other. Seats are always locked in ascending `seat_id` order, so a transaction only ever waits for a seat whose id is higher than every seat it already holds, and no circle of waits can form. The hold's lock query uses `FOR UPDATE OF ss`, which locks the `show_seats` rows and not the `seats` rows that every show of the theatre shares (`holds.go:53-54`). Tests against PostgreSQL, run with the race detector, show it: `TestHoldSeats_OverlappingRequestsInOppositeOrders_OneWinsWholeNoDeadlock_Concurrent` (`holds_test.go:139`), `TestCreateShow_SixteenAdminsOneSlot_ExactlyOneShow_Concurrent` (`shows_test.go:256`), the other `_Concurrent` tests in `holds_test.go` and `bookings_test.go`, and `TestStress_RandomMixedOperations_KeepEveryRule_Concurrent` (`stress_test.go:34`).

**3. Guarded UPDATEs with a row count.** Each `UPDATE show_seats` repeats the rule, whole or in part, in its `WHERE`, and the code compares the number of changed rows with the number it locked. A different number is a bug: the function returns an error, the transaction rolls back, and the API answers 500.

| Write | The `WHERE` repeats | Count check |
|---|---|---|
| hold seats | the seat is free: `status = 'available' OR (status = 'held' AND held_until <= now())` (`holds.go:108-114`) | `holds.go:121` |
| release a hold | the seat is still held by this hold: `hold_id = $2 AND status = 'held'` (`holds.go:190-194`) | `holds.go:200` |
| confirm a hold | the seat is still held by this hold: `hold_id = $3 AND status = 'held'` (`bookings.go:147-152`) | `bookings.go:158`, against the hold's `seat_count` |
| cancel a booking | the seat is still owned by this booking: `booking_id = $2` (`bookings.go:295-298`) | `bookings.go:304` |

Two of these do not repeat the whole rule: the confirm relies on its locked hold row, the cancel on a CHECK constraint:

- The confirm's `WHERE` does not repeat `held_until > now()`. Whether the hold has run out is decided once, on the locked hold row, in the same transaction and with the same `now()` (`bookings.go:84-88`, `bookings.go:105-108`). If someone took one of its seats after it ran out, fewer seats than `seat_count` still carry the hold, and the whole confirm is refused (`bookings.go:131-138`).
- The cancel's `WHERE` does not say `status = 'booked'`. The CHECK `show_seats_status_matches_owner` allows a `booking_id` only on a booked seat, so a seat owned by the booking is booked.

**4. Constraints that refuse a bad row anyway.** If the code above had a bug, the schema would still refuse a double booking:

- `booking_seats_one_active_per_seat`: a second active booking of a seat fails at the `INSERT INTO booking_seats` (`bookings.go:164-168`).
- `show_seats_status_matches_owner`: a seat cannot be held and booked at once, or booked without a booking.
- `bookings_hold_id_key`: one hold cannot become two bookings.
- `show_seats_pkey`: a seat cannot appear twice in one show.
- `booking_seats_show_id_seat_id_fkey`: a `booking_seats` row cannot name a seat that does not exist in the show it names. That this show is the booking's own is kept by the code, not by a constraint (`bookings.go:164-168`).

The first four are tested by writing the bad row straight into the table and checking which constraint refused it (`constraints_test.go:18`, `constraints_test.go:64`, `constraints_test.go:117`, `constraints_test.go:134`).

**5. Shows that overlap.** `createShowInTransaction` (`shows.go:42-116`):

1. locks the theatre row (`shows.go:56`), so two admins scheduling the same theatre go one at a time. Without this lock, clashing inserts at the same moment can make PostgreSQL report a deadlock instead of the overlap (`shows.go:50-55`);
2. refuses a start that is not in the future, by the database clock (`shows.go:66-72`);
3. looks for a show that overlaps, with the same range rule as the constraint, so the answer can name it (`shows.go:75-81`, query at `shows.go:121-125`);
4. inserts the show and one `show_seats` row for each seat of the theatre (`shows.go:91-106`).

The EXCLUDE constraint `shows_no_overlap` is the final guard; `constraints_test.go:148` shows it refusing an overlapping row written straight into the table. Under the theatre lock it is not expected to fire, because another transaction that adds a show to the theatre needs a KEY SHARE lock on the same theatre row for its foreign-key check, so it waits (`shows.go:83-89`). If it fires anyway (SQLSTATE `23P01`), `CreateShow` still answers `SHOW_OVERLAP` with the show it clashes with (`shows.go:29-30`, `shows.go:140-146`, `shows.go:152-163`).

## (c) The edge cases I identified and how I handled each, including concurrent users

Each row says what the code does, the HTTP answer, the words the app shows, and what proves it. The words come from `frontend/src/lib/messages.ts` or from the component that shows them; seat labels, names and times in them are examples.

In the Proof column:

- A Go test is named with its file, in `backend/internal/booking` or `backend/internal/httpapi`. The database tests run against a throwaway PostgreSQL, with the race detector: `docker compose -f docker-compose.test.yml run --rm tests`, then `docker compose -f docker-compose.test.yml down -v`.
- "smoke test" is a row of `backend/scripts/smoke.sh`, which sends real requests to a running API: `bash backend/scripts/smoke.sh`. Rows marked "short holds" run only when a hold lasts 10 seconds or less (`HOLD_SECONDS=5 docker compose up --build -d backend`). Afterwards `docker compose up --build -d backend` goes back to 5-minute holds; if the page then cannot reach the server, run `docker compose restart frontend`. Rows marked "started show" run only with `SMOKE_STARTED_SHOW=1 bash backend/scripts/smoke.sh`.
- "browser check" means a script ran the case in the app in a browser (headless Chrome, with two separate browser sessions where the case needs two people). The scripts are not in the repository.
- "none" means nothing checks it yet.

### Concurrent users

These rows rest on the locking described in (b). Besides the tests named in each row, `TestStress_RandomMixedOperations_KeepEveryRule_Concurrent` (stress_test.go) has 40 workers each do 120 random operations (hold, confirm, release, cancel, and letting a hold run out) on one show of 30 seats, and then checks that the stored rows still obey every rule.

| # | Case | How it is handled | HTTP result | What the user sees | Proof |
|---|---|---|---|---|---|
| E1 | Two (or sixty) users hold the same seat at the same moment | The seat's `show_seats` row is locked `FOR UPDATE`, so the requests queue. The first commits its hold; each later one then reads the seat as held and is refused. The page refreshes the map at once. | 201 for one; 409 `SEATS_UNAVAILABLE` for the rest | "Someone is checking out seat A5 right now. It may free up in a few minutes." | `TestHoldSeats_SixtyUsersOneSeat_ExactlyOneWins_Concurrent` (holds_test.go); smoke test (ten requests at once); browser check |
| E2 | Overlapping requests for several seats (A5 to A7 against A7 to A9, in any order) | Seats are locked in `seat_id` order, so the two cannot deadlock. All or nothing: the first request holds all its seats, the second holds none, and its error lists each taken seat with its label and status. | 201; 409 `SEATS_UNAVAILABLE` with `seats` | "A7 was just taken. Your other seats are still selected." The taken seats flash and leave the selection. | `TestHoldSeats_OverlappingRequestsInOppositeOrders_OneWinsWholeNoDeadlock_Concurrent`, `TestHoldSeats_SomeSeatsTaken_ListsEveryTakenSeatAndHoldsNothing` (holds_test.go); smoke test; browser check |
| E3 | Double click or retry on Confirm | The hold row is locked first. A hold that is already confirmed returns the booking it made, found through the unique `bookings.hold_id`. | 201 the first time; 200 with the same booking after that | The ticket page, once. | `TestConfirmHold_SameHoldTwice_ReturnsTheSameBooking` (bookings_test.go); smoke test; browser check |
| E4 | Two tabs confirm the same hold at the same moment | The hold row lock makes the confirms run one after the other. One creates the booking; the others get the same booking back. | 201 for one; 200 for the others | The ticket page, in every tab. | `TestConfirmHold_TwelveConfirmsOfOneHold_OneBookingForAll_Concurrent` (bookings_test.go) |
| E5 | The seat map is stale: a seat shows as free but is taken | The server decides, under its locks. The map refreshes every 4 seconds while the tab is visible, at once when the tab is shown again, and at once after a refused hold. Held and booked seats are drawn differently and are not buttons. | 409 `SEATS_UNAVAILABLE` | Held: "Someone is checking out seat A5 right now. It may free up in a few minutes." Booked: "Seat A5 was just taken. We've updated the map — please pick another." One of several seats: "A5 was just taken. Your other seats are still selected." | `TestHoldSeats_SeatHeldBySomeoneElse_IsUnavailableAsHeld`, `TestHoldSeats_BookedSeat_IsUnavailableAsBooked` (holds_test.go); smoke test; browser check |
| E6 | A seat I selected, but have not held yet, is taken while I look | The next refresh of the map shows it taken, and the page takes it out of the selection. | — | "A6 was just taken and has been removed from your selection." | checked in two browsers during development (not automated in this repo) |
| E7 | Confirm races Release (two tabs) | Both lock the hold row first, so one runs after the other. A release that comes first marks the hold `released`, and the confirm is refused. A confirm that comes first marks it `confirmed`, and the release is refused. | Release 204 and confirm 410 `HOLD_EXPIRED`, or confirm 201 and release 409 `HOLD_ALREADY_CONFIRMED` | Release first: the confirming tab shows "Your hold ended before the booking was confirmed. The seats were released — please choose again.", and a checkout of the released hold shows "This hold was released." Confirm first: the releasing tab shows "These seats are already booked.", then its checkout moves on to the ticket, or its seat page drops the "You're holding" banner. | `TestConfirmHold_RacingRelease_EndsOneWayOrTheOther_Concurrent`, `TestConfirmHold_ReleasedHold_IsRefusedAndBooksNothing` (bookings_test.go); browser check |
| E8 | Two admins create overlapping shows at the same moment | The theatre row is locked first, so the second admin's overlap check sees the first admin's show. The EXCLUDE constraint `shows_no_overlap` refuses an overlap in any case. | 201 for one; 409 `SHOW_OVERLAP` naming the other show | "This overlaps with Paper Boats (6:30 PM – 9:00 PM) in this theatre." | `TestCreateShow_SixteenAdminsOneSlot_ExactlyOneShow_Concurrent` (shows_test.go); `TestSchema_OverlappingShowsInOneTheatre_AreRefused` (constraints_test.go) |
| E9 | A cancel and a new hold reach the same seats together | Both lock the seats in `seat_id` order. A hold that waits for the cancel then reads the seats as free; a hold that locks them first finds them booked. | Cancel 200; hold 201 or 409 `SEATS_UNAVAILABLE` | The usual answers: "Booking cancelled. Seats A5, A6 are available again." for the cancel, and the checkout or the words of E5 for the hold. | `TestCancelBooking_CancelAndNewHoldOnTheSameSeats_EndConsistently_Concurrent` (bookings_test.go) |

### Holds and expiry

| # | Case | How it is handled | HTTP result | What the user sees | Proof |
|---|---|---|---|---|---|
| E10 | The hold is not confirmed within 5 minutes | Nothing runs when it ends. Its seats read as available through `show_seat_status`, and the next hold may take them. At checkout the countdown reaches 0 and a dialog opens. "Hold them again" asks for a new hold on the same seats; if any were taken, the seat page opens with the seats that are still free selected (but see the second known gap). The checkout keeps the seat list it was opened with (in the browser's history entry, so also after a reload), because the API's answer for an expired hold leaves out a seat someone has taken since. | — | A dialog titled "Time's up" saying "Your seats were released.", with [Back to seat map] [Hold them again]. If a seat was taken meanwhile, "Hold them again" is refused with a message naming the taken seat, as in E1 and E2, for example "C1 was just taken. Your other seats are still selected." Known gaps: first, a checkout opened by its address (typed in, or in a new tab) has no seat list in its history entry. If it loads the hold after the hold ran out, also on a reload, it knows only the seats nobody has taken since. It then asks for those alone, without a word about the others, and if none are left it offers only [Back to seat map]. Second, when this tab showed the seat map while the hold still ran (for example Back from the checkout, then Continue to checkout), a refused "Hold them again" opens the seat page with none of the free seats selected, although the message says "Your other seats are still selected." The page selects only seats its cached seat map shows as free, and that copy is from while the hold ran. | `TestHoldSeats_ExpiredHold_SeatsReadAsAvailableWithoutCleanup`, `TestHoldSeats_ExpiredHold_SeatsCanBeHeldByAnotherUser` (holds_test.go); smoke test (short holds); browser check |
| E11 | Confirm after the hold has run out | The locked hold row has `expires_at <= now()`, so the confirm is refused and nothing is booked. | 410 `HOLD_EXPIRED` | "Your hold ended before the booking was confirmed. The seats were released — please choose again." | `TestConfirmHold_AfterExpiry_IsRefusedAndBooksNothing` (bookings_test.go); smoke test (short holds) |
| E12 | The hold ran out, someone took one of its seats, then the late confirm arrives | When the hold row says it has run out, as E11. `now()` is fixed when a transaction starts, so a confirm that started just before the end can still pass that check; it then finds fewer seats under the hold than the hold was made for, and refuses the whole booking. Never a partial booking. | 410 `HOLD_EXPIRED` | As E11. | `TestConfirmHold_LostSeatAfterExpiry_RejectsTheWholeBooking_Concurrent` (bookings_test.go); smoke test (short holds) |
| E13 | Seats held by someone else | The map draws them striped. They are not buttons, and their tooltip says "Held by another customer — may free up in a few minutes". One known gap: a seat page left open while this tab's own hold on those seats ended (released or run out) still calls them "held by you" until it loads that hold again, on a reload or when the tab is shown again. A hold request for them is refused, and the error gives their status as `held`. | 409 `SEATS_UNAVAILABLE` | "Someone is checking out seat B3 right now. It may free up in a few minutes." | `TestHoldSeats_SeatHeldBySomeoneElse_IsUnavailableAsHeld` (holds_test.go); smoke test |
| E14 | "Change seats" on the checkout page | The hold is released and its seats are free at once. The page waits for a fresh seat map, then opens it with the same seats selected; only seats that are free on that map are kept, up to the seat limit. | 204 | The seat map with the seats selected again. | `TestReleaseHold_ActiveHold_FreesItsSeatsAtOnce` (holds_test.go); smoke test |
| E15 | Refresh on the checkout page | The page loads the hold by the id in its address. The countdown is measured from the server's clock in the answer. | 200 | The same page, with the correct time left. | `TestGetHold_ReportsWhatHappenedToTheHold` (holds_test.go); smoke test; browser check |
| E16 | Browser Back from checkout while the hold is live | The tab keeps the hold id for the show in session storage, and the seat page asks for that hold. If the user holds other seats from there instead, the new hold is made first and the older one is then released, so its seats are not left blocked until it runs out. | — | "You're holding A5, A6 — 3:12 left." with [Continue to checkout] [Release seats]. | checked in two browsers during development; the release of the older hold checked in Chrome before submission (neither is automated in this repo) |
| E17 | Release twice, or release after the hold has run out | Harmless. A released hold is left as it is. An expired hold frees only the seats that still carry it; a seat someone else has taken since stays theirs. | 204 | — | `TestReleaseHold_Twice_IsHarmless`, `TestReleaseHold_AfterExpiry_IsHarmless`, `TestReleaseHold_AfterExpiry_LeavesSeatsTakenSinceAlone` (holds_test.go); smoke test (the row after expiry: short holds) |
| E18 | Release a hold that is already confirmed | Refused; the seats stay booked. | 409 `HOLD_ALREADY_CONFIRMED` | "These seats are already booked." Then the checkout moves on to the ticket, or the seat page drops the "You're holding" banner. | `TestReleaseHold_ConfirmedHold_IsRefusedAndSeatsStayBooked` (holds_test.go); smoke test |
| E19 | Unknown or malformed hold id | An id that is not a UUID never reaches the database. | Unknown id: 404 `HOLD_NOT_FOUND`. Malformed id: 400 `BAD_REQUEST` for GET and DELETE; 422 `VALIDATION_FAILED` with `fields.hold_id` for a confirm. | "We couldn't find that checkout session. Please pick your seats again." with [Back to theatres]. | `TestGetHold_UnknownOrMalformedID_IsNotFound`, `TestReleaseHold_UnknownOrMalformedID_IsNotFound` (holds_test.go); `TestConfirmHold_UnknownHold_IsNotFound`, `TestConfirmHold_InvalidDetails_NameTheWrongField` (bookings_test.go); smoke test. The two holds_test.go tests call the booking package, which answers `HOLD_NOT_FOUND` for a malformed id without asking the database; the 400 for GET and DELETE comes from the handlers and is checked only by the smoke test. |
| E20 | The browser's clock is wrong | The countdown uses the server's clock from the API's answer; the browser's clock only measures how long ago the answer arrived. The server decides expiry with `now()` in any case. | — | The correct countdown. | none |

### Started, sold-out and unknown shows

| # | Case | How it is handled | HTTP result | What the user sees | Proof |
|---|---|---|---|---|---|
| E21 | Hold or confirm for a show that has started | Refused when `starts_at <= now()` on the database clock. A checkout whose show has started says so before any confirm is sent. | 409 `SHOW_STARTED` | "This show has already started. Booking is closed." At checkout it comes with [Choose another show]. | `TestHoldSeats_ShowHasStarted_IsRefusedAndHoldsNothing` (holds_test.go); `TestConfirmHold_ShowHasStarted_IsRefusedAndBooksNothing` (bookings_test.go); smoke test (started show; the confirm row also needs holds longer than 15 seconds); browser check |
| E22 | Opening a show that has started | The seat map is read-only: a banner says why, no seat is a button, and there is nothing to hold. In the show list its time is marked "Started" and is not a link. | 200 with `started: true` | "This show has started — booking is closed." | smoke test (started show); browser check (the read-only seat page) |
| E23 | A sold-out show | A show with no available seat (every seat booked, or under a live hold) is sold out. Its showtime is not a link; the seat page has a "Sold out" badge and no hold button. | 200 | "Sold out", with "Every seat is booked or held right now." | checked in a browser during development (not automated in this repo) |
| E24 | Unknown theatre or show id | Not found; the web app shows its not-found page. | 404 `THEATRE_NOT_FOUND` or `SHOW_NOT_FOUND` | "We couldn't find that theatre." or "We couldn't find that show.", with [Back to theatres]. | `TestHoldSeats_UnknownShow_IsNotFound` (holds_test.go); smoke test; browser check |
| E25 | A theatre with no shows on a day | That day's list is empty. On the day the demo data is seeded, every theatre has shows on all seven days the page offers, so this appears only on a later day. | 200 | "No shows on this day." | none |

### Input checks

| # | Case | How it is handled | HTTP result | What the user sees | Proof |
|---|---|---|---|---|---|
| E26 | No seats selected | The hold button is disabled and reads "Select seats to continue". The API refuses an empty list. | 422 `NO_SEATS` | The button "Select seats to continue" stays disabled. A direct API call with no seats gets 422 with the message "Select at least one seat." | `TestHoldSeats_InvalidSeatList_IsRefusedWithItsOwnCode` (holds_test.go); `TestValidateSeatIDs` (validate_test.go); smoke test |
| E27 | More than 10 seats | The limit is `MAX_SEATS_PER_BOOKING` (10 by default), sent with the seat map. An 11th tap adds nothing and shows the message. The API refuses a longer list. | 422 `TOO_MANY_SEATS` | "You can book up to 10 seats at a time." | `TestHoldSeats_InvalidSeatList_IsRefusedWithItsOwnCode`, `TestHoldSeats_TenSeats_AreAllowed` (holds_test.go); `TestValidateSeatIDs` (validate_test.go); smoke test |
| E28 | The same seat twice in one request | Refused before the database is asked. The app cannot send this request: a second tap on a seat deselects it. | 422 `DUPLICATE_SEATS` | — (a direct API call gets "A seat was selected twice.") | `TestHoldSeats_InvalidSeatList_IsRefusedWithItsOwnCode` (holds_test.go); `TestValidateSeatIDs` (validate_test.go); smoke test |
| E29 | A seat that is not in this show, or does not exist | The lock query finds fewer rows than ids, so the whole request is refused and nothing is held. The app cannot send this request: it sends only seat ids of this show. | 422 `INVALID_SEATS` | — (a direct API call gets "Some of those seats don't exist in this hall.") | `TestHoldSeats_SeatNotInThisShow_IsInvalidAndHoldsNothing` (holds_test.go); smoke test |
| E30 | Name empty, one character, over 80, or only spaces | Trimmed, then counted in characters; control characters are refused too. The CHECK on `bookings.customer_name` has the same length rule. | 422 `VALIDATION_FAILED`, `fields.customer_name` | "Enter your name (2–80 characters)." | `TestConfirmHold_InvalidDetails_NameTheWrongField` (bookings_test.go); `TestValidateName` (validate_test.go); smoke test |
| E31 | Phone with letters, too short or too long, or starting with 0 to 5 | Refused. | 422 `VALIDATION_FAILED`, `fields.phone` | "Enter a valid 10-digit mobile number, e.g. 98765 43210." | `TestConfirmHold_InvalidDetails_NameTheWrongField`, `TestCancelBooking_InvalidPhone_IsRefusedOnThePhoneField` (bookings_test.go); `TestNormalisePhone` (validate_test.go); smoke test |
| E32 | Phone written as `+91 98765-43210`, `09876543210` or `919876543210` | Stored as the 10 digits `9876543210`, so a lookup finds every booking of the number, and a cancel accepts any of these forms. | 201 | — | `TestConfirmHold_PhoneInAnotherFormat_IsStoredAsTenDigits`, `TestCancelBooking_PhoneInAnotherFormat_StillMatches` (bookings_test.go); `TestNormalisePhone` (validate_test.go); smoke test |
| E33 | Malformed JSON, a wrong type, an unknown field, two JSON values, or a body over 1 MB | Refused before any work is done. The app cannot send such a request: it builds every body itself and checks each field first. | 400 `BAD_REQUEST` | — (a direct API call gets "Something went wrong with that request. Please try again.") | `TestDecodeJSON_BodyThatIsNotOneKnownJSONValue_IsRefused`, `TestDecodeJSON_BodyOverOneMegabyte_IsRefused`, `TestWriteBadRequest_AnswersBadRequestInTheEnvelope` (respond_test.go); smoke test |
| E34 | An id in the path that is not a number (`/api/shows/abc`) | The API refuses any id that is not a positive whole number, 0 and negative numbers included. The web app shows its not-found page for such an address without asking the API. | 400 `BAD_REQUEST` | "We couldn't find that show." (or "We couldn't find that theatre.") with [Back to theatres]. | `TestPathID_AnythingElse_IsRefused` (respond_test.go); smoke test |
| E35 | SQL injection in a text field | Every value is a `$n` parameter, never part of the SQL text. A name like `'); DROP TABLE bookings;--` is stored and shown as typed; a phone like that fails the phone check. | 201; 422 for the phone | — | smoke test |
| E36 | A name with emoji, or in Malayalam or Hindi script | Accepted. The length is counted in characters, in Go and in the CHECK. | 201 | — | `TestConfirmHold_NameInAnyScript_IsAccepted` (bookings_test.go); `TestValidateName` (validate_test.go) |

### Bookings and cancelling

| # | Case | How it is handled | HTTP result | What the user sees | Proof |
|---|---|---|---|---|---|
| E37 | Cancel a booking | The booking row is locked, then its seats. The seats are available at once. The booking stays, with `status = 'cancelled'` and `cancelled_at`, and its `booking_seats` rows stay with `active = false`. | 200 | "Booking cancelled. Seats A5, A6 are available again." (one seat: "Booking cancelled. Seat A5 is available again.") | `TestCancelBooking_ConfirmedBooking_FreesSeatsAndKeepsHistory` (bookings_test.go); smoke test; browser check |
| E38 | Cancel twice | The booking row lock makes two cancels run one after the other; the second sees the booking cancelled. | 409 `ALREADY_CANCELLED` | "This booking was already cancelled." | `TestCancelBooking_Twice_IsRefusedTheSecondTime`, `TestCancelBooking_EightCancelsOfOneBooking_ExactlyOneCancels_Concurrent` (bookings_test.go); smoke test; browser check |
| E39 | Cancel with the wrong phone, or someone else's reference | The same answer as an unknown reference, so the answer never shows that a booking exists. The page always cancels with the number the list was looked up with. | 404 `BOOKING_NOT_FOUND` | — (the page cannot send a wrong phone; a direct API call gets 404 with the message "No booking matches that reference and phone number.") | `TestCancelBooking_WrongPhoneOrUnknownReference_IsNotFound` (bookings_test.go); smoke test |
| E40 | Cancel after the show has started | Refused by the database clock. Once the show has started, the booking card has no Cancel button (`can_cancel` is false). | 409 `SHOW_STARTED` | "This show has already started, so the booking can't be cancelled." | `TestCancelBooking_ShowHasStarted_IsRefused` (bookings_test.go); smoke test (started show); browser check (no Cancel button) |
| E41 | Book seats again after their booking was cancelled | Works: the cancelled booking's rows are no longer in `booking_seats_one_active_per_seat`. The old booking keeps its seats as history. | 201 | — | `TestConfirmHold_SeatsOfACancelledBooking_CanBeBookedAgain` (bookings_test.go); `TestSchema_CancelledBookingOfASeat_DoesNotBlockANewBooking` (constraints_test.go); smoke test |
| E42 | Look up a phone that has no bookings | An empty list, not an error. | 200 | "No bookings found for 98765 43210." with "Check the number, or book seats for a show." and [Browse theatres]. | smoke test |
| E43 | Look up an invalid phone | The page checks the number before sending it. The API refuses an invalid or missing phone. | 422 `VALIDATION_FAILED`, `fields.phone` | "Enter a valid 10-digit mobile number, e.g. 98765 43210." | smoke test |
| E44 | Unknown booking reference in the address | Not found. Text that is not shaped like a reference gets the same answer without reaching the database. | 404 `BOOKING_NOT_FOUND` | "We couldn't find that booking." with [Back to theatres]. | smoke test; browser check |

### Shows and the admin page

| # | Case | How it is handled | HTTP result | What the user sees | Proof |
|---|---|---|---|---|---|
| E45 | A show that starts in the past | Refused by the database clock (`starts_at <= now()`). The date picker also greys out past days. | 422 `VALIDATION_FAILED`, `fields.starts_at` | "Start time must be in the future." | `TestCreateShow_StartInThePast_IsRefusedOnStartsAt` (shows_test.go); smoke test |
| E46 | A show that overlaps another show of the same theatre | Refused; the answer names the show it clashes with. | 409 `SHOW_OVERLAP` | "This overlaps with Paper Boats (6:30 PM – 9:00 PM) in this theatre." | `TestCreateShow_OverlappingShow_IsRefusedAndNamesTheClash` (shows_test.go); `TestSchema_OverlappingShowsInOneTheatre_AreRefused` (constraints_test.go); smoke test; browser check |
| E47 | A show that starts exactly when the previous one ends | Allowed: a time range includes its start and not its end. | 201 | "Show added", with the title, day and time. | `TestCreateShow_BackToBackShows_AreAllowed` (shows_test.go); `TestSchema_ShowsThatDoNotOverlapInOneTheatre_AreAllowed` (constraints_test.go); smoke test |
| E48 | The same time in another theatre | Allowed: the overlap rule compares the shows of one theatre only. | 201 | "Show added", with the title, day and time. | `TestCreateShow_SameTimeInAnotherTheatre_IsAllowed` (shows_test.go); smoke test |
| E49 | Empty title, title over 120 characters, duration outside 30 to 300 minutes, or a date that is not valid | The form checks first. The API checks every field and names each wrong one. It also refuses a show that would end after the year 9999, because times in JSON have four-digit years. | 422 `VALIDATION_FAILED`, one entry per wrong field | "Enter a movie name (up to 120 characters)." / "Duration must be between 30 and 300 minutes." / "Enter a valid date and time." | `TestCreateShow_InvalidInput_IsRefusedFieldByField`, `TestCreateShow_LimitsOfTitleAndDuration_AreAllowed` (shows_test.go); `TestValidateShowInput` (validate_test.go); smoke test |
| E50 | Unknown theatre | Refused. The form picks the theatre from a list, so only a direct API call can send an unknown id. The admin show list answers 404 for an unknown `theatre_id` and 400 for one that is not a positive whole number. | 404 `THEATRE_NOT_FOUND` | "That theatre doesn't exist." | `TestCreateShow_UnknownTheatre_IsNotFound` (shows_test.go); smoke test |

### Errors, start-up and configuration

| # | Case | How it is handled | HTTP result | What the user sees | Proof |
|---|---|---|---|---|---|
| E51 | The database is down, or another unexpected error | The cause goes to the log only. The client gets a generic answer with no SQL in it, and a handler that panics gets the same. `GET /api/health` answers `{"status":"unavailable","database":"unreachable"}`. | 500 `INTERNAL_ERROR`; health 503 | "Something went wrong on our side. Please try again." with [Retry]. | `TestWriteError_UnexpectedError_Answers500WithoutItsCause`, `TestWriteError_UnexpectedError_LogsItsCause`, `TestRouter_HandlerThatPanics_AnswersAGenericJSON500` (respond_test.go). The health 503 has no test. |
| E52 | The network drops, or the API cannot be reached | Each request gives up after 10 seconds, and an answer that is not the API's own JSON (such as nginx's 502 page) counts as no answer. A page that cannot load shows the message with [Retry]. A seat map that has loaded stays on screen, its header shows the message, and its refresh every 4 seconds picks up again by itself. | — | "Can't reach the server. Check your connection." with [Retry]. On the seat map the button reads "Retrying…" while it works. | checked in two browsers during development (not automated in this repo) |
| E53 | The API starts before the database is ready | Compose starts the API only after the database's health check (`pg_isready` over TCP) passes. The API also tries to connect up to 30 times, one second apart, each try limited to 5 seconds. | — | — | none |
| E54 | The containers are restarted | The data is kept in the `db-data` volume. The seed runs only while the `theatres` table is empty. A live hold keeps its expiry, because `expires_at` and `held_until` are stored times compared with `now()`. | — | — | none |
| E55 | Unknown route, or wrong method, under `/api` | JSON, not HTML. A 405 lists the allowed methods in an `Allow` header. | 404 `NOT_FOUND`; 405 `METHOD_NOT_ALLOWED` | — (the app does not send such requests) | `TestRouter_UnknownPathUnderAPI_AnswersJSON404`, `TestRouter_KnownPathWithAnotherMethod_AnswersJSON405WithAllow` (respond_test.go); smoke test |
| E56 | The computer has no internet (the browser says "offline"), but the app runs locally | TanStack Query sends every request whatever the browser's online flag says (`networkMode: 'always'`). | — | The app works as usual. | none |
| E57 | `APP_TIMEZONE` is misspelt | At start-up the API runs `SELECT now() AT TIME ZONE $1` with the setting. If PostgreSQL does not know the zone, the API stops with a message that names `APP_TIMEZONE` and the zone. The web app always shows India time, whatever `APP_TIMEZONE` says. | — | — | none |

## (d) What is incomplete, known bugs, and what I would do with more time

- **Polling instead of live updates.** The seat map refreshes every 4 seconds while its tab is visible; other pages update when they are opened. With more time I'd push updates with Server-Sent Events.
- **A phone number is enough to see and cancel its bookings.** Without login, the lookup by phone returns each booking with its reference, and cancelling needs only the reference and that phone. Next step: a one-time code sent to the phone.
- **Phone numbers in the web server log.** "My bookings" sends the phone in the URL (`?phone=`), so nginx's access log stores it. The API's own log doesn't. Next step: send it in a POST body.
- **No limit per user.** One person can keep holding seats without booking. Next step: rate limiting.
- **A very fast double click on "Hold seats and continue".** Two clicks a few milliseconds apart send two hold requests. The first creates a hold that the page loses track of; the second is refused because those seats are now held. The user is then told someone else is checking out their own seats, and the seats stay blocked until that hold runs out after 5 minutes. Next step: ignore further clicks immediately in the click handler (the button is deliberately not disabled, so keyboard focus stays on it), and an idempotency key on hold requests, which would also cover a lost response.
- **nginx keeps the backend's address from start-up.** If only the backend container is recreated and gets a new address, the page says the server can't be reached until `docker compose restart frontend`. This is in the README.
- **Testing gaps:** there are no frontend or browser tests in the repository; the browser checks were scripts and an AI-driven pass in Chrome, run during development. Not tested in Safari, Firefox, on a real phone or with a screen reader.
- **Smaller limits:** whole-booking cancellation only, "My bookings" shows the latest 50, Indian phone numbers and IST only.

## (e) How I used AI, including at least one thing the AI got wrong that I fixed

I used AI heavily and openly, and I take responsibility for everything submitted.

- **Claude** researched how booking sites (BookMyShow, District, Justickets) present showtimes and seat maps, and ways to prevent double booking in PostgreSQL. It proposed the design: the schema, the SQL for every booking step and the edge-case list. I approved that design and the rules for the build: simple code I can explain, a fixed lock order, small commits, nothing out of scope. The design was checked against a real PostgreSQL server with concurrency tests before any code was written.
- **Claude Code** built the app in phases, each on its own branch, with several agents working on separate files at the same time. It ran the tests, the API smoke script, browser checks and a final audit by independent reviewer agents. I reviewed and approved Phase 0 before it was merged. For Phases 1–7 I let it run and land each phase without stopping for my review, to meet the deadline, and followed its progress reports. I decided a number of open points along the way, for example keeping the nginx setup as it is, the show timetable, and fixing (rather than only documenting) that a repeated confirm returned the full phone number.
- **What I checked myself:** I ran the finished app locally and used it, and the demo video shows two windows trying to book the same seats.
- **Who wrote this file:** Claude Code wrote sections (b) and (c). Claude drafted (a), (d) and (e) from my answers; I corrected them, and an AI fact-check against the project's records showed me what to fix.

Things the AI got wrong. The first four were caught by the AI itself, through its tests, its reviews or while writing its own log, not by me:

1. **A deadlock under concurrent admin requests (design stage).** The first design relied only on a database constraint to stop overlapping shows. A test with 16 simultaneous "create show" requests got "deadlock detected" errors in 45 of about 4,000 attempts. The data stayed correct, but the error was wrong. Fix: lock the theatre row first, so admins scheduling the same theatre go one at a time.
2. **The seat map didn't admit the server was down.** With the backend stopped, the page kept saying "Live · updated just now" and showed no error for about fifteen seconds or more. Fix: no silent retries on the seat-map refresh, and a 10-second time limit on every request.
3. **The browser Back button showed my own seats as "just taken".** After "Change seats", holding again and pressing Back, the page re-selected the seats I was holding and warned they had been taken. Fix: the pre-selected seats are used only once.
4. **A "fix" that made a correct comment wrong.** A reviewer agent said a comment about the 2-minute connection limit was untrue. The AI checked the low-level connection code the reviewer pointed to, agreed, and changed the comment. But the app connects through the connection pool, which does set that limit, so the original comment was right and was restored. Lesson: check the code the app actually uses.
5. **The one I decided to fix: a repeated confirm returned the full phone number.** The AI built it so that confirming the same hold a second time returned the first booker's full phone number to anyone with the hold id. Its final audit found it, and I decided it had to be fixed, not just documented: the repeat answer now masks the phone, like the ticket page does. I did not catch any of these mistakes myself; next time I would review each phase before it is merged.
