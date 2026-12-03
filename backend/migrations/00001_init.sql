-- Matinee: initial schema (PostgreSQL 18).

-- +goose Up

-- Needed so the EXCLUDE constraint on shows can compare theatre_id with "=".
CREATE EXTENSION IF NOT EXISTS btree_gist;

-- A venue. The brief says: each theatre has exactly ONE screen with a fixed layout.
-- The btrim(...) <> '' checks are needed on top of NOT NULL, because NOT NULL
-- still accepts an empty text and a text made only of spaces.
CREATE TABLE theatres (
    id         BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    name       TEXT        NOT NULL UNIQUE CHECK (btrim(name) <> ''),
    location   TEXT        NOT NULL CHECK (btrim(location) <> ''),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- The physical seats of a theatre's single screen (the fixed layout).
-- row_label + seat_number is what people read ("A5").
-- grid_row + grid_col is where the seat is drawn; a skipped column is an aisle,
-- a skipped row is a cross-aisle. Different theatres simply have different rows here.
CREATE TABLE seats (
    id          BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    theatre_id  BIGINT NOT NULL REFERENCES theatres (id),
    row_label   TEXT   NOT NULL CHECK (row_label ~ '^[A-Z]{1,2}$'),
    seat_number INT    NOT NULL CHECK (seat_number BETWEEN 1 AND 99),
    grid_row    INT    NOT NULL CHECK (grid_row > 0),
    grid_col    INT    NOT NULL CHECK (grid_col > 0),
    UNIQUE (theatre_id, row_label, seat_number),  -- "A5" exists once per theatre
    UNIQUE (theatre_id, grid_row, grid_col)       -- two seats can't share one cell
);

-- A screening of a movie in a theatre.
-- The brief gives no duration; ends_at = starts_at + duration (default 150 min),
-- computed when the show is created. It exists so overlaps can be rejected.
CREATE TABLE shows (
    id          BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    theatre_id  BIGINT      NOT NULL REFERENCES theatres (id),
    movie_title TEXT        NOT NULL CHECK (char_length(btrim(movie_title)) BETWEEN 1 AND 120),
    starts_at   TIMESTAMPTZ NOT NULL,
    ends_at     TIMESTAMPTZ NOT NULL,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    CHECK (ends_at > starts_at),
    -- One screen per theatre => two shows in the same theatre may not overlap in time.
    -- Like UNIQUE, but for "overlaps" instead of "equals". [start, end) so back-to-back is fine.
    CONSTRAINT shows_no_overlap EXCLUDE USING gist (
        theatre_id WITH =,
        tstzrange(starts_at, ends_at) WITH &&
    )
);
-- "Shows of this theatre, in time order" — the query behind the show list.
CREATE INDEX shows_theatre_starts_idx ON shows (theatre_id, starts_at);

-- A temporary 5-minute reservation made when the user goes to checkout.
-- There is no 'expired' status on purpose: expiry is a function of time
-- (expires_at <= now()), nothing "happens" at that moment, so it is derived, not stored.
CREATE TABLE holds (
    id         UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    show_id    BIGINT      NOT NULL REFERENCES shows (id),
    seat_count INT         NOT NULL CHECK (seat_count > 0),  -- confirm must still own all of them
    status     TEXT        NOT NULL DEFAULT 'active'
               CHECK (status IN ('active', 'confirmed', 'released')),
    expires_at TIMESTAMPTZ NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- A confirmed purchase. Never deleted; cancelling is a status change.
CREATE TABLE bookings (
    id            BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    reference     TEXT        NOT NULL UNIQUE,                   -- shown to the user, e.g. BK-7Q4X2M
    show_id       BIGINT      NOT NULL REFERENCES shows (id),
    hold_id       UUID        NOT NULL UNIQUE REFERENCES holds (id),  -- one booking per hold => confirm is idempotent
    customer_name TEXT        NOT NULL CHECK (char_length(btrim(customer_name)) BETWEEN 2 AND 80),
    phone         TEXT        NOT NULL CHECK (phone ~ '^[6-9][0-9]{9}$'),  -- normalised 10-digit Indian mobile
    status        TEXT        NOT NULL DEFAULT 'confirmed' CHECK (status IN ('confirmed', 'cancelled')),
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    cancelled_at  TIMESTAMPTZ,
    -- The status and the time of cancelling can never disagree:
    -- cancelled_at is filled in exactly when the status is 'cancelled'.
    CHECK ((status = 'cancelled') = (cancelled_at IS NOT NULL))
);
-- "My bookings" lookup by phone, newest first.
CREATE INDEX bookings_phone_idx ON bookings (phone, created_at DESC);

-- Per-show inventory: one row per seat per show, created together with the show.
-- THESE are the rows every write locks (in seat_id order) before changing anything.
CREATE TABLE show_seats (
    show_id    BIGINT NOT NULL REFERENCES shows (id),
    seat_id    BIGINT NOT NULL REFERENCES seats (id),
    status     TEXT   NOT NULL DEFAULT 'available' CHECK (status IN ('available', 'held', 'booked')),
    hold_id    UUID        REFERENCES holds (id),
    held_until TIMESTAMPTZ,            -- copy of holds.expires_at, written once with the hold
    booking_id BIGINT      REFERENCES bookings (id),
    PRIMARY KEY (show_id, seat_id),    -- a seat exists exactly once per show
    -- The status and the "owner" columns can never disagree.
    CONSTRAINT show_seats_status_matches_owner CHECK (
           (status = 'available' AND hold_id IS NULL     AND held_until IS NULL     AND booking_id IS NULL)
        OR (status = 'held'      AND hold_id IS NOT NULL AND held_until IS NOT NULL AND booking_id IS NULL)
        OR (status = 'booked'    AND hold_id IS NULL     AND held_until IS NULL     AND booking_id IS NOT NULL)
    )
);
-- No extra indexes: every query filters by show_id (the primary-key prefix)
-- and a show has on the order of 100 rows.

-- Which seats a booking bought. Kept after cancellation (history for "My bookings"),
-- and the partial unique index is the last line of defence against double booking:
-- even if application code were wrong, two ACTIVE bookings can never share a seat.
CREATE TABLE booking_seats (
    booking_id BIGINT  NOT NULL REFERENCES bookings (id),
    show_id    BIGINT  NOT NULL,
    seat_id    BIGINT  NOT NULL,
    active     BOOLEAN NOT NULL DEFAULT true,   -- false once the booking is cancelled
    PRIMARY KEY (booking_id, seat_id),
    -- The pair must be a row of show_seats, so a booking can only contain
    -- seats that exist in that show.
    FOREIGN KEY (show_id, seat_id) REFERENCES show_seats (show_id, seat_id)
);
CREATE UNIQUE INDEX booking_seats_one_active_per_seat
    ON booking_seats (show_id, seat_id) WHERE active;

-- Read model: what a seat's status is *right now*.
-- An expired hold is simply an available seat, so reads never need a cleanup job.
CREATE VIEW show_seat_status AS
SELECT ss.show_id,
       ss.seat_id,
       CASE WHEN ss.status = 'held' AND ss.held_until <= now() THEN 'available'
            ELSE ss.status
       END AS status
FROM show_seats ss;

-- +goose Down

-- The opposite order of creation: a table can only be dropped once no other
-- table and no view still points at it. The three indexes need no line of
-- their own, because an index is dropped together with its table.
DROP VIEW show_seat_status;
DROP TABLE booking_seats;
DROP TABLE show_seats;
DROP TABLE bookings;
DROP TABLE holds;
DROP TABLE shows;
DROP TABLE seats;
DROP TABLE theatres;

-- The btree_gist extension stays. The Up part only creates it IF NOT EXISTS,
-- so it may have been in this database before the migration ran, and other
-- tables may depend on it. Removing it is not ours to do.
