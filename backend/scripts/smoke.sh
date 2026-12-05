#!/usr/bin/env bash
#
# Smoke test of the booking API over HTTP.
#
#   bash backend/scripts/smoke.sh                          # API at http://localhost:8080
#   bash backend/scripts/smoke.sh http://localhost:9090    # API somewhere else
#
# It sends real requests to a running API and checks the status code and the
# error code, one row per edge case that a request can reach. Each row prints
# PASS, FAIL or SKIP, the edge-case number (E1-E57; "API" marks a rule of the
# API contract that is not an edge case) and what it checks. The script exits
# with 1 when a row fails, and with 2 when nothing answers at the address.
#
# It does not depend on the demo data. It reads the theatres from
# GET /api/theatres (the API cannot create theatres, so one must exist; the demo
# data has three) and creates its own shows with POST /api/admin/shows on a
# random day centuries ahead, so it can run again and again on one database.
# Its shows are called "Smoke test <number>" and stay in the database.
#
# Two groups of rows are skipped unless asked for:
#   E10-E12        expired holds. They run only when a hold lasts 10 seconds or
#                  less: HOLD_SECONDS=5 docker compose up --build -d backend
#   E21, E22, E40  a started show. They run only with SMOKE_STARTED_SHOW=1:
#                    SMOKE_STARTED_SHOW=1 bash backend/scripts/smoke.sh
#                  The admin API refuses a start in the past, so the script
#                  creates a 30-minute show that starts 8 seconds later by the
#                  server's clock, waits until it has started and checks what is
#                  refused. That show stays in today's list of its theatre, which
#                  is why it is not done by default.
#
# Needs bash 3.2+ (macOS ships 3.2), curl, grep, sed, tr, date, mktemp, sleep
# and rm. No jq: values are read from the JSON with grep and sed. That works
# because the API writes compact JSON ("key":value, no spaces).

set -u

base_url="${1:-http://localhost:8080}"
base_url="${base_url%/}"

# curl writes each answer into files in this folder; it is removed at the end.
work_dir=$(mktemp -d)
trap 'rm -rf "$work_dir"' EXIT

# ---------------------------------------------------------------------------
# Reporting: one line per row
# ---------------------------------------------------------------------------

passed=0
failed=0
skipped=0

# pass CASE DESCRIPTION
pass() {
	passed=$((passed + 1))
	printf 'PASS  %-4s %s\n' "$1" "$2"
}

# fail CASE DESCRIPTION WHAT_HAPPENED
fail() {
	failed=$((failed + 1))
	printf 'FAIL  %-4s %s\n' "$1" "$2"
	printf '           %s\n' "$3"
}

# skip CASE DESCRIPTION REASON
skip() {
	skipped=$((skipped + 1))
	printf 'SKIP  %-4s %s\n' "$1" "$2"
	printf '           %s\n' "$3"
}

section() {
	printf '\n%s\n' "$1"
}

summary() {
	printf '\n%s passed, %s failed, %s skipped\n' "$passed" "$failed" "$skipped"
}

# stop REASON: ends the run early, when the rows that follow cannot work.
stop() {
	printf '\nStopped: %s\n' "$1"
	summary
	exit 1
}

# ---------------------------------------------------------------------------
# Sending a request and reading the answer
# ---------------------------------------------------------------------------

# request METHOD PATH [BODY]
# Sends one request. The answer is kept in three variables that every check
# below reads: status (201, 409, ...; 000 when nothing answered), headers, body.
request() {
	rm -f "$work_dir/headers" "$work_dir/body"
	if [ "$#" -ge 3 ]; then
		# The body goes through a file: a body over 1 MB is too long for a
		# command-line argument.
		printf '%s' "$3" > "$work_dir/request"
		status=$(curl --silent --max-time 20 --request "$1" "$base_url$2" \
			--header 'Content-Type: application/json' \
			--data-binary "@$work_dir/request" \
			--dump-header "$work_dir/headers" --output "$work_dir/body" \
			--write-out '%{http_code}')
	else
		status=$(curl --silent --max-time 20 --request "$1" "$base_url$2" \
			--dump-header "$work_dir/headers" --output "$work_dir/body" \
			--write-out '%{http_code}')
	fi
	headers=""
	body=""
	# Header lines end in \r\n; tr removes the \r. $(< file) is the file's text.
	if [ -f "$work_dir/headers" ]; then headers=$(tr -d '\r' < "$work_dir/headers"); fi
	if [ -f "$work_dir/body" ]; then body=$(< "$work_dir/body"); fi
}

# header NAME: the value of header NAME in the last answer.
header() {
	printf '%s\n' "$headers" | grep -i "^$1:" | sed -n '1s/^[^:]*: *//p'
}

answer_is_json() {
	header Content-Type | grep -qi '^application/json'
}

# json_text KEY: the first text value of KEY in the last body.
#   {"booking":{"reference":"BK-7Q4X2M",...}}   json_text reference -> BK-7Q4X2M
json_text() {
	printf '%s' "$body" | grep -o "\"$1\":\"[^\"]*\"" | sed -n '1s/^[^:]*:"\(.*\)"$/\1/p'
}

# json_number KEY: the first number value of KEY in the last body.
json_number() {
	printf '%s' "$body" | grep -o "\"$1\":[0-9][0-9]*" | sed -n '1s/^[^:]*://p'
}

# excerpt: the start of the last body, for FAIL lines.
excerpt() {
	printf '%s' "${body:0:240}"
}

# seat_object SEAT_ID: the JSON object of one seat in the last body, from a
# seat map or from error.seats, e.g. {"id":105,"label":"A5","status":"held"}.
# A seat object holds no other object, so '{[^{}]*}' finds each one whole.
seat_object() {
	printf '%s' "$body" | grep -o '{[^{}]*}' | grep "\"id\":$1[,}]" | grep '"status":"' | sed -n 1p
}

# seat_status SEAT_ID: available, held or booked; empty when the seat is not there.
seat_status() {
	seat_object "$1" | sed -n 's/.*"status":"\([a-z]*\)".*/\1/p'
}

# available_seats: the ids of the available seats in the last seat map, one per line.
available_seats() {
	printf '%s' "$body" | grep -o '{[^{}]*"status":"available"[^{}]*}' | sed 's/.*"id":\([0-9]*\).*/\1/'
}

# nth N LIST: line N of LIST.
nth() {
	printf '%s\n' "$2" | sed -n "$1p"
}

# hold_id_in_answer: the hold's id in the last answer. It is the only id that
# is text (a UUID); every other id is a number.
hold_id_in_answer() {
	printf '%s' "$body" | grep -o '"id":"[^"]*"' | sed -n '1s/^"id":"\(.*\)"$/\1/p'
}

# created_show_id: the id of the show the last answer created, from its
# Location header (/api/shows/12), or from the body when the header is missing.
created_show_id() {
	local location
	location=$(header Location)
	if [ -n "$location" ]; then
		printf '%s' "${location##*/}"
	else
		json_number id
	fi
}

# ---------------------------------------------------------------------------
# Request bodies and test data
# ---------------------------------------------------------------------------

# seats_json "105 106"  ->  {"seat_ids":[105,106]}
seats_json() {
	local list="" id
	for id in $1; do
		list="$list,$id"
	done
	printf '{"seat_ids":[%s]}' "${list#,}"
}

# booking_json HOLD_ID NAME PHONE
booking_json() {
	printf '{"hold_id":"%s","customer_name":"%s","phone":"%s"}' "$1" "$2" "$3"
}

# phone_json PHONE: the body of a cancel request.
phone_json() {
	printf '{"phone":"%s"}' "$1"
}

# show_json THEATRE_ID TITLE STARTS_AT DURATION_MINUTES
show_json() {
	printf '{"theatre_id":%s,"movie_title":"%s","starts_at":"%s","duration_minutes":%s}' "$1" "$2" "$3" "$4"
}

# letters COUNT CHARACTER: CHARACTER, COUNT times. printf pads the number 0 with
# zeros to COUNT digits, and tr turns every zero into CHARACTER.
letters() {
	printf "%0${1}d" 0 | tr 0 "$2"
}

# random_phone: a valid mobile number that no earlier run is likely to have used.
random_phone() {
	printf '9%04d%05d' $((RANDOM % 10000)) $((RANDOM % 100000))
}

# pick_slot: a random day centuries ahead, where no other show is likely to
# be, and an hour on it. Sets slot_day (e.g. 2417-03-09) and slot_hour (0-19).
pick_slot() {
	slot_day=$(printf '%04d-%02d-%02d' $((2100 + RANDOM % 800)) $((1 + RANDOM % 12)) $((1 + RANDOM % 28)))
	slot_hour=$((RANDOM % 20))
}

# slot_time HOUR MINUTE: that time on the slot day, in UTC, e.g. 2417-03-09T08:30:00Z.
slot_time() {
	printf '%sT%02d:%02d:00Z' "$slot_day" "$1" "$2"
}

# book SEAT_ID NAME PHONE [SHOW_ID]: holds one seat and confirms the hold, the
# way a customer does. The last answer is the confirmation (or the refused
# hold), and reference is the new booking's reference.
book() {
	local show="${4:-$show_id}" hold
	reference=""
	request POST "/api/shows/$show/holds" "$(seats_json "$1")"
	if [ "$status" != 201 ]; then
		return
	fi
	hold=$(hold_id_in_answer)
	request POST /api/bookings "$(booking_json "$hold" "$2" "$3")"
	reference=$(json_text reference)
}

# epoch_of TIME: seconds since 1970 for an RFC 3339 time in UTC, such as
# 2026-12-04T10:15:30.123Z; empty for any other form. GNU date (Linux) and BSD
# date (macOS) read a date with different options, so both are tried.
epoch_of() {
	local plain
	case "$1" in
		*Z) plain=$(printf '%s' "$1" | sed 's/\.[0-9]*//; s/Z$//; s/T/ /') ;;
		*) return ;;
	esac
	date -u -d "$plain" +%s 2>/dev/null || date -u -j -f '%Y-%m-%d %H:%M:%S' "$plain" +%s 2>/dev/null
}

# utc_time SECONDS: the RFC 3339 time in UTC for seconds since 1970.
utc_time() {
	date -u -d "@$1" +%Y-%m-%dT%H:%M:%SZ 2>/dev/null || date -u -r "$1" +%Y-%m-%dT%H:%M:%SZ 2>/dev/null
}

# ---------------------------------------------------------------------------
# Checks: each prints one row about the last answer
# ---------------------------------------------------------------------------

# expect_status CASE DESCRIPTION STATUS
# The last answer has STATUS and, unless it is 204 No Content, a JSON body.
expect_status() {
	if [ "$status" != "$3" ]; then
		fail "$1" "$2" "got $status $(excerpt)"
	elif [ "$status" != 204 ] && ! answer_is_json; then
		fail "$1" "$2" "got Content-Type '$(header Content-Type)', want application/json"
	else
		pass "$1" "$2"
	fi
}

# expect_error CASE DESCRIPTION STATUS CODE
# The last answer is the JSON error envelope with STATUS and error.code CODE.
expect_error() {
	local code
	code=$(json_text code)
	if [ "$status" != "$3" ] || [ "$code" != "$4" ]; then
		fail "$1" "$2" "got $status ${code:-(no error code)} $(excerpt)"
	elif ! answer_is_json; then
		fail "$1" "$2" "got Content-Type '$(header Content-Type)', want application/json"
	else
		pass "$1" "$2"
	fi
}

# expect_invalid_field CASE DESCRIPTION FIELD
# The last answer is 422 VALIDATION_FAILED, and error.fields names FIELD.
expect_invalid_field() {
	local code
	code=$(json_text code)
	if [ "$status" != 422 ] || [ "$code" != VALIDATION_FAILED ]; then
		fail "$1" "$2" "got $status ${code:-(no error code)} $(excerpt)"
	elif ! printf '%s' "$body" | grep -q "\"fields\":{[^}]*\"$3\":"; then
		fail "$1" "$2" "error.fields does not name $3: $(excerpt)"
	elif ! answer_is_json; then
		fail "$1" "$2" "got Content-Type '$(header Content-Type)', want application/json"
	else
		pass "$1" "$2"
	fi
}

# expect_equal CASE DESCRIPTION GOT WANT
expect_equal() {
	if [ "$3" = "$4" ]; then
		pass "$1" "$2"
	else
		fail "$1" "$2" "got '$3', want '$4'"
	fi
}

# expect_contains CASE DESCRIPTION TEXT PART: PART appears in TEXT, exactly.
expect_contains() {
	if printf '%s' "$3" | grep -qF -- "$4"; then
		pass "$1" "$2"
	else
		fail "$1" "$2" "no '$4' in: ${3:0:240}"
	fi
}

# ---------------------------------------------------------------------------
# The rows that wait (called at the end)
# ---------------------------------------------------------------------------

# check_expired_holds: E10-E12. A hold that has run out is just available
# seats: no job runs, the next request simply sees them as free.
check_expired_holds() {
	local reason expired_hold late_hold
	if [ "$hold_seconds" -gt 10 ]; then
		reason="a hold lasts $hold_seconds s here; start the API with HOLD_SECONDS=5 to run this row"
		skip E10 "the seat of an expired hold reads as available" "$reason"
		skip E11 "confirm an expired hold -> 410 HOLD_EXPIRED" "$reason"
		skip E12 "confirm an expired hold after someone took one of its seats -> 410 HOLD_EXPIRED" "$reason"
		skip E17 "release an expired hold -> 204" "$reason"
		return
	fi

	request POST "/api/shows/$show_id/holds" "$(seats_json "$expiry_seat")"
	expired_hold=$(hold_id_in_answer)
	request POST "/api/shows/$show_id/holds" "$(seats_json "$late_seat $taken_seat")"
	late_hold=$(hold_id_in_answer)
	printf '           waiting %s s for two holds to expire\n' $((hold_seconds + 1))
	sleep $((hold_seconds + 1))

	request GET "/api/shows/$show_id"
	expect_equal E10 "the seat of an expired hold reads as available" "$(seat_status "$expiry_seat")" available
	request GET "/api/holds/$expired_hold"
	expect_equal E10 "the hold itself reads as expired" "$(json_text status)" expired
	request POST /api/bookings "$(booking_json "$expired_hold" "Asha Nair" "$phone")"
	expect_error E11 "confirm an expired hold -> 410 HOLD_EXPIRED" 410 HOLD_EXPIRED

	request POST "/api/shows/$show_id/holds" "$(seats_json "$taken_seat")"
	expect_status E12 "someone else holds one seat of a second expired hold -> 201" 201
	request POST /api/bookings "$(booking_json "$late_hold" "Asha Nair" "$phone")"
	expect_error E12 "then the second hold is confirmed -> 410 HOLD_EXPIRED" 410 HOLD_EXPIRED
	request GET "/api/shows/$show_id"
	expect_equal E12 "no partial booking: its other seat is still available" "$(seat_status "$late_seat")" available

	request DELETE "/api/holds/$expired_hold"
	expect_status E17 "release an expired hold -> 204" 204
}

skip_started_show() {
	skip E21 "hold seats in a show that has started -> 409 SHOW_STARTED" "$1"
	skip E21 "confirm a hold once its show has started -> 409 SHOW_STARTED" "$1"
	skip E22 "the seat map of a started show says started: true" "$1"
	skip E40 "cancel a booking once its show has started -> 409 SHOW_STARTED" "$1"
}

# check_started_show: E21, E22, E40. Booking and cancelling close when the
# show starts.
check_started_show() {
	local now starts_at theatre soon_show soon_seats soon_hold soon_reference
	request GET "/api/shows/$show_id"
	now=$(epoch_of "$(json_text server_time)")
	if [ -z "$now" ]; then
		skip_started_show "could not read server_time as a UTC time"
		return
	fi
	starts_at=$(utc_time $((now + 8)))

	# Any theatre with a free half hour from now will do.
	soon_show=""
	for theatre in $theatre_ids; do
		request POST /api/admin/shows "$(show_json "$theatre" "$title (starts now)" "$starts_at" 30)"
		if [ "$status" = 201 ]; then
			soon_show=$(created_show_id)
			break
		fi
	done
	if [ -z "$soon_show" ]; then
		skip_started_show "no theatre has a free half hour from now (last answer: $status $(excerpt))"
		return
	fi

	# While the show has not started: book one seat and hold another.
	request GET "/api/shows/$soon_show"
	soon_seats=$(available_seats)
	book "$(nth 1 "$soon_seats")" "Asha Nair" "$phone" "$soon_show"
	expect_status E40 "book a seat before the show starts -> 201" 201
	soon_reference=$reference
	request POST "/api/shows/$soon_show/holds" "$(seats_json "$(nth 2 "$soon_seats")")"
	expect_status E21 "hold a seat before the show starts -> 201" 201
	soon_hold=$(hold_id_in_answer)

	printf '           waiting 10 s for the show to start\n'
	sleep 10

	request POST "/api/shows/$soon_show/holds" "$(seats_json "$(nth 3 "$soon_seats")")"
	expect_error E21 "hold seats in a show that has started -> 409 SHOW_STARTED" 409 SHOW_STARTED
	if [ "$hold_seconds" -gt 15 ]; then
		request POST /api/bookings "$(booking_json "$soon_hold" "Asha Nair" "$phone")"
		expect_error E21 "confirm a hold once its show has started -> 409 SHOW_STARTED" 409 SHOW_STARTED
	else
		skip E21 "confirm a hold once its show has started -> 409 SHOW_STARTED" \
			"a hold lasts $hold_seconds s here, so it runs out before the show starts"
	fi
	request GET "/api/shows/$soon_show"
	expect_contains E22 "the seat map of a started show says started: true" "$body" '"started":true'
	request POST "/api/bookings/$soon_reference/cancel" "$(phone_json "$phone")"
	expect_error E40 "cancel a booking once its show has started -> 409 SHOW_STARTED" 409 SHOW_STARTED
	request GET "/api/bookings/$soon_reference"
	expect_contains E40 "that booking says can_cancel: false" "$body" '"can_cancel":false'
}

# ===========================================================================
# The rows
# ===========================================================================

printf 'Smoke test of the API at %s\n' "$base_url"

section "Setup: a theatre and a show of our own"

request GET /api/health
if [ "$status" = 000 ]; then
	printf 'Nothing answers at %s. Start the API first: docker compose up --build\n' "$base_url"
	exit 2
fi
expect_status API "GET /api/health -> 200" 200

request GET /api/theatres
expect_status API "GET /api/theatres -> 200" 200
# Theatres are the only objects in this answer that have an "id".
theatre_ids=$(printf '%s' "$body" | grep -o '"id":[0-9]*' | sed 's/"id"://')
theatre_a=$(nth 1 "$theatre_ids")
theatre_b=$(nth 2 "$theatre_ids")
if [ -z "$theatre_a" ]; then
	stop "GET /api/theatres lists no theatre, and the API cannot create one. Start it with SEED_DEMO_DATA=true."
fi

title="Smoke test $RANDOM"
phone=$(random_phone)        # the customer of this run
other_phone=$(random_phone)  # E39: a phone that does not match
format_phone=$(random_phone) # E32: booked three times, written three ways
unused_phone=$(random_phone) # E42: has no bookings
unknown_hold=00000000-0000-4000-8000-000000000000

# Our show: two hours in the first theatre, on a random day. If that slot is
# taken (409), another one is tried.
show_id=""
attempt=1
while [ -z "$show_id" ] && [ "$attempt" -le 5 ]; do
	pick_slot
	request POST /api/admin/shows "$(show_json "$theatre_a" "$title" "$(slot_time "$slot_hour" 0)" 120)"
	if [ "$status" = 201 ]; then
		show_id=$(created_show_id)
	elif [ "$status" != 409 ]; then
		break
	fi
	attempt=$((attempt + 1))
done
expect_status API "POST /api/admin/shows -> 201 (our show)" 201
if [ -z "$show_id" ]; then
	stop "without a show of its own the script cannot go on."
fi
expect_equal API "the 201 has Location: /api/shows/{id}" "$(header Location)" "/api/shows/$show_id"

request GET "/api/shows/$show_id"
expect_status API "GET /api/shows/{id} -> 200 (the seat map)" 200
seat_ids=$(available_seats)
hold_seconds=$(json_number hold_seconds)
max_seats=$(json_number max_seats_per_booking)
if [ -n "$hold_seconds" ] && [ -n "$max_seats" ]; then
	pass API "the seat map gives its limits (a hold lasts $hold_seconds s, up to $max_seats seats)"
else
	fail API "the seat map gives limits.hold_seconds and limits.max_seats_per_booking" "$(excerpt)"
	# The documented defaults, so the rows below can still run.
	hold_seconds=${hold_seconds:-300}
	max_seats=${max_seats:-10}
fi
not_utc=$(printf '%s' "$body" | grep -oE '"(starts_at|ends_at|server_time)":"[^"]*"' | grep -v 'Z"$')
expect_equal API "times are RFC 3339 in UTC (they end in Z)" "$not_utc" ""
if [ "$(printf '%s\n' "$seat_ids" | grep -c '[0-9]')" -lt 17 ]; then
	stop "our show has fewer than 17 available seats, and the rows below need 17."
fi

# Each group of rows uses its own seats, so the groups cannot disturb each other.
held_seat=$(nth 1 "$seat_ids")       # E5, E13, E14, E15, E17
race_seat=$(nth 2 "$seat_ids")       # E1
shared_seat=$(nth 5 "$seat_ids")     # E2: in both groups
first_group="$(nth 3 "$seat_ids") $(nth 4 "$seat_ids") $shared_seat"
second_only_1=$(nth 6 "$seat_ids")   # E2: only in the second group
second_only_2=$(nth 7 "$seat_ids")
booked_seat=$(nth 8 "$seat_ids")     # E3, E5, E18, E37-E41
form_seat=$(nth 9 "$seat_ids")       # E30, E31
format_seat_1=$(nth 10 "$seat_ids")  # E32
format_seat_2=$(nth 11 "$seat_ids")
format_seat_3=$(nth 12 "$seat_ids")
injection_seat=$(nth 13 "$seat_ids") # E35
spare_seat=$(nth 14 "$seat_ids")     # E28, E29
expiry_seat=$(nth 15 "$seat_ids")    # E10, E11, E17
late_seat=$(nth 16 "$seat_ids")      # E12: stays with the expired hold
taken_seat=$(nth 17 "$seat_ids")     # E12: someone else takes it

section "Admin: creating shows"

request POST /api/admin/shows "$(show_json "$theatre_a" "$title" "2020-01-01T18:30:00+05:30" 120)"
expect_invalid_field E45 "a show that starts in the past -> 422 fields.starts_at" starts_at

request POST /api/admin/shows "$(show_json "$theatre_a" "$title (overlap)" "$(slot_time "$slot_hour" 30)" 60)"
expect_error E46 "a show that overlaps ours in the same theatre -> 409 SHOW_OVERLAP" 409 SHOW_OVERLAP
expect_equal E46 "error.overlaps names our show" "$(json_text movie_title)" "$title"

request POST /api/admin/shows "$(show_json "$theatre_a" "$title" "$(slot_time $((slot_hour + 2)) 0)" 30)"
expect_status E47 "a show that starts the minute ours ends -> 201" 201

foreign_seat=""
if [ -n "$theatre_b" ]; then
	request POST /api/admin/shows "$(show_json "$theatre_b" "$title" "$(slot_time "$slot_hour" 0)" 120)"
	expect_status E48 "a show at the same time in another theatre -> 201" 201
	if [ "$status" = 201 ]; then
		request GET "/api/shows/$(created_show_id)"
		foreign_seat=$(nth 1 "$(available_seats)") # a seat of another theatre, for E29
	fi
else
	skip E48 "a show at the same time in another theatre -> 201" "the API has only one theatre"
fi

# These use the slot of our show on purpose: if a check were missing, the
# answer would be 409 SHOW_OVERLAP and no stray show would be created.
request POST /api/admin/shows "$(show_json "$theatre_a" "" "$(slot_time "$slot_hour" 0)" 120)"
expect_invalid_field E49 "an empty title -> 422 fields.movie_title" movie_title
request POST /api/admin/shows "$(show_json "$theatre_a" "$(letters 121 T)" "$(slot_time "$slot_hour" 0)" 120)"
expect_invalid_field E49 "a title of 121 characters -> 422 fields.movie_title" movie_title
request POST /api/admin/shows "$(show_json "$theatre_a" "$title" "$(slot_time "$slot_hour" 0)" 29)"
expect_invalid_field E49 "29 minutes long -> 422 fields.duration_minutes" duration_minutes
request POST /api/admin/shows "$(show_json "$theatre_a" "$title" "$(slot_time "$slot_hour" 0)" 301)"
expect_invalid_field E49 "301 minutes long -> 422 fields.duration_minutes" duration_minutes
request POST /api/admin/shows "$(show_json "$theatre_a" "$title" "next Friday at 6" 120)"
expect_invalid_field E49 "a start that is not a date -> 422 fields.starts_at" starts_at

request POST /api/admin/shows "$(show_json 999999999 "$title" "$(slot_time "$slot_hour" 0)" 120)"
expect_error E50 "a show in a theatre that does not exist -> 404 THEATRE_NOT_FOUND" 404 THEATRE_NOT_FOUND
request GET "/api/admin/shows?theatre_id=999999999"
expect_error E50 "the admin list of a theatre that does not exist -> 404 THEATRE_NOT_FOUND" 404 THEATRE_NOT_FOUND

section "Holding seats"

request POST "/api/shows/$show_id/holds" "$(seats_json "$held_seat")"
expect_status API "POST /api/shows/{id}/holds -> 201" 201
held_hold=$(hold_id_in_answer)
expect_equal API "the 201 has Location: /api/holds/{id}" "$(header Location)" "/api/holds/$held_hold"

request GET "/api/holds/$held_hold"
expect_status E15 "GET /api/holds/{id} -> 200 (a refreshed checkout finds its hold)" 200
expect_equal E15 "the hold reads as active" "$(json_text status)" active

request POST "/api/shows/$show_id/holds" "$(seats_json "$held_seat")"
expect_error E5 "hold a seat someone holds (the map was stale) -> 409 SEATS_UNAVAILABLE" 409 SEATS_UNAVAILABLE
expect_equal E13 "error.seats lists that seat with status held" "$(seat_status "$held_seat")" held
expect_contains API "error.seats gives the seat's label" "$(seat_object "$held_seat")" '"label":"'

request DELETE "/api/holds/$held_hold"
expect_status E14 "release the hold (Change seats) -> 204" 204
request GET "/api/shows/$show_id"
expect_equal E14 "its seat is available again at once" "$(seat_status "$held_seat")" available
request DELETE "/api/holds/$held_hold"
expect_status E17 "release the same hold again -> 204" 204

# E1: ten customers ask for the same seat at the same moment. Each curl runs
# in the background (&), so the requests reach the API together; wait waits
# for all of them.
race_body=$(seats_json "$race_seat")
racer=1
while [ "$racer" -le 10 ]; do
	curl --silent --max-time 20 --request POST "$base_url/api/shows/$show_id/holds" \
		--header 'Content-Type: application/json' --data-binary "$race_body" \
		--output "$work_dir/race-body-$racer" --write-out '%{http_code}' \
		> "$work_dir/race-status-$racer" &
	racer=$((racer + 1))
done
wait

winners=0
refused=0
racer=1
while [ "$racer" -le 10 ]; do
	race_status=$(< "$work_dir/race-status-$racer")
	if [ "$race_status" = 201 ]; then
		winners=$((winners + 1))
	elif [ "$race_status" = 409 ] && grep -q '"code":"SEATS_UNAVAILABLE"' "$work_dir/race-body-$racer" 2>/dev/null; then
		refused=$((refused + 1))
	fi
	racer=$((racer + 1))
done
expect_equal E1 "10 holds of one seat at the same moment: exactly one 201" "$winners" 1
expect_equal E1 "and nine 409 SEATS_UNAVAILABLE" "$refused" 9
request GET "/api/shows/$show_id"
expect_equal E1 "the seat map shows that seat held" "$(seat_status "$race_seat")" held

request POST "/api/shows/$show_id/holds" "$(seats_json "$first_group")"
expect_status E2 "hold three seats -> 201" 201
request POST "/api/shows/$show_id/holds" "$(seats_json "$shared_seat $second_only_1 $second_only_2")"
expect_error E2 "hold three seats that share one with them -> 409 SEATS_UNAVAILABLE" 409 SEATS_UNAVAILABLE
expect_equal E2 "error.seats names the shared seat" "$(seat_status "$shared_seat")" held
request GET "/api/shows/$show_id"
expect_equal E2 "all or nothing: the refused request held none of its seats" \
	"$(seat_status "$second_only_1") $(seat_status "$second_only_2")" "available available"

section "Seat requests that break a rule"

request POST "/api/shows/$show_id/holds" '{"seat_ids":[]}'
expect_error E26 "hold no seats -> 422 NO_SEATS" 422 NO_SEATS

# One id more than the limit. They are checked before any seat is looked at.
too_many=""
number=1
while [ "$number" -le $((max_seats + 1)) ]; do
	too_many="$too_many $number"
	number=$((number + 1))
done
request POST "/api/shows/$show_id/holds" "$(seats_json "$too_many")"
expect_error E27 "hold $((max_seats + 1)) seats (the limit is $max_seats) -> 422 TOO_MANY_SEATS" 422 TOO_MANY_SEATS

request POST "/api/shows/$show_id/holds" "$(seats_json "$spare_seat $spare_seat")"
expect_error E28 "the same seat twice in one request -> 422 DUPLICATE_SEATS" 422 DUPLICATE_SEATS

request POST "/api/shows/$show_id/holds" "$(seats_json "$spare_seat 999999999")"
expect_error E29 "a seat that does not exist, next to a real one -> 422 INVALID_SEATS" 422 INVALID_SEATS
if [ -n "$foreign_seat" ]; then
	request POST "/api/shows/$show_id/holds" "$(seats_json "$spare_seat $foreign_seat")"
	expect_error E29 "a seat of another theatre, next to a real one -> 422 INVALID_SEATS" 422 INVALID_SEATS
else
	skip E29 "a seat of another theatre -> 422 INVALID_SEATS" "needs our show in a second theatre (E48)"
fi
request GET "/api/shows/$show_id"
expect_equal E29 "nothing was held: the real seat is still available" "$(seat_status "$spare_seat")" available

section "Booking and cancelling"

request POST "/api/shows/$show_id/holds" "$(seats_json "$booked_seat")"
booking_hold=$(hold_id_in_answer)
request POST /api/bookings "$(booking_json "$booking_hold" "Asha Nair" "$phone")"
expect_status E3 "confirm a hold -> 201" 201
reference=$(json_text reference)
expect_equal E3 "the 201 has Location: /api/bookings/{reference}" "$(header Location)" "/api/bookings/$reference"
expect_contains E3 "the 201 carries the phone in full" "$body" "\"phone\":\"$phone\""

request POST /api/bookings "$(booking_json "$booking_hold" "Asha Nair" "$phone")"
expect_status E3 "confirm the same hold again (double click) -> 200" 200
expect_equal E3 "the second answer is the same booking" "$(json_text reference)" "$reference"
expect_equal E3 "the second answer has no Location header" "$(header Location)" ""
expect_contains E3 "the second answer masks the phone: ••••••${phone:6:4}" "$body" "\"phone\":\"••••••${phone:6:4}\""

request DELETE "/api/holds/$booking_hold"
expect_error E18 "release a confirmed hold -> 409 HOLD_ALREADY_CONFIRMED" 409 HOLD_ALREADY_CONFIRMED

request POST "/api/shows/$show_id/holds" "$(seats_json "$booked_seat")"
expect_error E5 "hold a booked seat -> 409 SEATS_UNAVAILABLE" 409 SEATS_UNAVAILABLE
expect_equal E5 "error.seats lists that seat with status booked" "$(seat_status "$booked_seat")" booked

request GET "/api/bookings/$reference"
expect_status API "GET /api/bookings/{reference} -> 200" 200
expect_contains API "it masks the phone: ••••••${phone:6:4}" "$body" "\"phone\":\"••••••${phone:6:4}\""

request POST "/api/bookings/$reference/cancel" "$(phone_json "$other_phone")"
expect_error E39 "cancel with a phone that does not match -> 404 BOOKING_NOT_FOUND" 404 BOOKING_NOT_FOUND
request POST /api/bookings/BK-ZZZZZZ/cancel "$(phone_json "$phone")"
expect_error E39 "cancel an unknown reference -> the same 404 BOOKING_NOT_FOUND" 404 BOOKING_NOT_FOUND

request POST "/api/bookings/$reference/cancel" "$(phone_json "$phone")"
expect_status E37 "cancel with the right phone -> 200" 200
expect_equal E37 "the booking reads as cancelled" "$(json_text status)" cancelled
request GET "/api/shows/$show_id"
expect_equal E37 "its seat is available again at once" "$(seat_status "$booked_seat")" available

request POST "/api/bookings/$reference/cancel" "$(phone_json "$phone")"
expect_error E38 "cancel it again -> 409 ALREADY_CANCELLED" 409 ALREADY_CANCELLED

book "$booked_seat" "Ravi Menon" "$phone"
expect_status E41 "book the cancelled seat again -> 201" 201

request GET /api/bookings/BK-ZZZZZZ
expect_error E44 "an unknown booking reference -> 404 BOOKING_NOT_FOUND" 404 BOOKING_NOT_FOUND

section "Customer details"

# The same live hold for every refused detail: the details are checked first,
# so the hold is not used up.
request POST "/api/shows/$show_id/holds" "$(seats_json "$form_seat")"
form_hold=$(hold_id_in_answer)

request POST /api/bookings "$(booking_json "$form_hold" "" "$phone")"
expect_invalid_field E30 "an empty name -> 422 fields.customer_name" customer_name
request POST /api/bookings "$(booking_json "$form_hold" "A" "$phone")"
expect_invalid_field E30 "a name of one letter -> 422 fields.customer_name" customer_name
request POST /api/bookings "$(booking_json "$form_hold" "     " "$phone")"
expect_invalid_field E30 "a name of only spaces -> 422 fields.customer_name" customer_name
request POST /api/bookings "$(booking_json "$form_hold" "$(letters 81 a)" "$phone")"
expect_invalid_field E30 "a name of 81 characters -> 422 fields.customer_name" customer_name

request POST /api/bookings "$(booking_json "$form_hold" "Asha Nair" 98765abcde)"
expect_invalid_field E31 "a phone with letters -> 422 fields.phone" phone
request POST /api/bookings "$(booking_json "$form_hold" "Asha Nair" 98765)"
expect_invalid_field E31 "a phone that is too short -> 422 fields.phone" phone
request POST /api/bookings "$(booking_json "$form_hold" "Asha Nair" 98765432101)"
expect_invalid_field E31 "a phone of 11 digits -> 422 fields.phone" phone
request POST /api/bookings "$(booking_json "$form_hold" "Asha Nair" 5876543210)"
expect_invalid_field E31 "a phone that starts with 5 -> 422 fields.phone" phone

first_five=${format_phone:0:5}
last_five=${format_phone:5:5}
book "$format_seat_1" "Asha Nair" "+91 $first_five-$last_five"
expect_status E32 "book with the phone written +91 $first_five-$last_five -> 201" 201
book "$format_seat_2" "Asha Nair" "0$format_phone"
expect_status E32 "book with the phone written 0$format_phone -> 201" 201
book "$format_seat_3" "Asha Nair" "91$format_phone"
expect_status E32 "book with the phone written 91$format_phone -> 201" 201
# In a URL, + is written %2B and a space %20.
request GET "/api/bookings?phone=%2B91%20$first_five%20$last_five"
expect_status E32 "look up the phone written +91 $first_five $last_five -> 200" 200
expect_equal E32 "the lookup finds all three bookings" "$(printf '%s' "$body" | grep -o '"reference":"' | grep -c .)" 3

injection="'); DROP TABLE bookings;--"
book "$injection_seat" "$injection" "$phone"
expect_status E35 "book with the name $injection -> 201" 201
injection_reference=$reference
request GET "/api/bookings/$injection_reference"
expect_equal E35 "the name is stored as plain text" "$(json_text customer_name)" "$injection"
request GET "/api/bookings?phone=$phone"
expect_status E35 "the bookings can still be listed afterwards -> 200" 200
expect_contains E35 "the list includes that booking" "$body" "\"reference\":\"$injection_reference\""
request GET "/api/bookings?phone=9876543210%27%20OR%20%271%27%3D%271"
expect_invalid_field E35 "look up the phone 9876543210' OR '1'='1 -> 422 fields.phone" phone

request GET "/api/bookings?phone=$unused_phone"
expect_status E42 "look up a phone with no bookings -> 200" 200
expect_contains E42 "the answer is an empty list" "$body" '"bookings":[]'
request GET "/api/bookings?phone=12345"
expect_invalid_field E43 "look up an invalid phone -> 422 fields.phone" phone
request GET /api/bookings
expect_invalid_field E43 "look up without a phone -> 422 fields.phone" phone

section "Requests that are not well-formed"

request POST /api/bookings '{bad'
expect_error E33 "malformed JSON -> 400 BAD_REQUEST" 400 BAD_REQUEST
request POST /api/bookings '{"hold_id":123,"customer_name":"Asha Nair","phone":"9876543210"}'
expect_error E33 "a number where text belongs -> 400 BAD_REQUEST" 400 BAD_REQUEST
# The next bodies name a hold that does not exist: if the API let the mistake
# through, the answer would be 404 HOLD_NOT_FOUND or 422, never a booking.
request POST /api/bookings "$(printf '{"hold_id":"%s","customer_name":"Asha Nair","phone":"9876543210","seat_ids":[1]}' "$unknown_hold")"
expect_error E33 "an unknown field -> 400 BAD_REQUEST" 400 BAD_REQUEST
request POST /api/bookings "$(booking_json "$unknown_hold" "Asha Nair" 9876543210)$(booking_json "$unknown_hold" "Asha Nair" 9876543210)"
expect_error E33 "two JSON values in one body -> 400 BAD_REQUEST" 400 BAD_REQUEST
request POST /api/bookings "$(booking_json "$unknown_hold" "$(letters 1048576 a)" 9876543210)"
expect_error E33 "a body over 1 MB -> 400 BAD_REQUEST" 400 BAD_REQUEST
request POST "/api/shows/$show_id/holds" '{"seat_ids":"A1"}'
expect_error E33 "hold with text instead of a list of ids -> 400 BAD_REQUEST" 400 BAD_REQUEST
request POST /api/admin/shows "$(show_json "$theatre_a" "$title" "$(slot_time "$slot_hour" 0)" '"120"')"
expect_error E33 "a show whose duration is text -> 400 BAD_REQUEST" 400 BAD_REQUEST

section "Unknown and malformed ids"

request GET "/api/holds/$unknown_hold"
expect_error E19 "GET an unknown hold -> 404 HOLD_NOT_FOUND" 404 HOLD_NOT_FOUND
request DELETE "/api/holds/$unknown_hold"
expect_error E19 "release an unknown hold -> 404 HOLD_NOT_FOUND" 404 HOLD_NOT_FOUND
request POST /api/bookings "$(booking_json "$unknown_hold" "Asha Nair" "$phone")"
expect_error E19 "confirm an unknown hold -> 404 HOLD_NOT_FOUND" 404 HOLD_NOT_FOUND
request GET /api/holds/not-a-hold-id
expect_error E19 "GET a malformed hold id -> 400 BAD_REQUEST" 400 BAD_REQUEST
request DELETE /api/holds/not-a-hold-id
expect_error E19 "release a malformed hold id -> 400 BAD_REQUEST" 400 BAD_REQUEST
request POST /api/bookings "$(booking_json not-a-hold-id "Asha Nair" "$phone")"
expect_invalid_field E19 "confirm a malformed hold id -> 422 fields.hold_id" hold_id

request GET /api/theatres/999999999
expect_error E24 "an unknown theatre -> 404 THEATRE_NOT_FOUND" 404 THEATRE_NOT_FOUND
request GET /api/theatres/999999999/shows
expect_error E24 "the shows of an unknown theatre -> 404 THEATRE_NOT_FOUND" 404 THEATRE_NOT_FOUND
request GET /api/shows/999999999
expect_error E24 "an unknown show -> 404 SHOW_NOT_FOUND" 404 SHOW_NOT_FOUND
request POST /api/shows/999999999/holds '{"seat_ids":[1]}'
expect_error E24 "hold seats in an unknown show -> 404 SHOW_NOT_FOUND" 404 SHOW_NOT_FOUND

request GET /api/shows/abc
expect_error E34 "GET /api/shows/abc -> 400 BAD_REQUEST" 400 BAD_REQUEST
request GET /api/theatres/abc/shows
expect_error E34 "GET /api/theatres/abc/shows -> 400 BAD_REQUEST" 400 BAD_REQUEST
request POST /api/shows/abc/holds '{"seat_ids":[1]}'
expect_error E34 "POST /api/shows/abc/holds -> 400 BAD_REQUEST" 400 BAD_REQUEST

section "Routes and failures"

request GET /api/no-such-page
expect_error E55 "an unknown route -> 404 NOT_FOUND in JSON" 404 NOT_FOUND
request DELETE /api/theatres
expect_error E55 "a known route with another method -> 405 METHOD_NOT_ALLOWED in JSON" 405 METHOD_NOT_ALLOWED
expect_contains E55 "the 405 has an Allow header that lists GET" "$(header Allow)" GET
skip E51 "a database failure -> 500 INTERNAL_ERROR, health 503" \
	"cannot be caused from outside; stop the database by hand to see it"

section "Expired holds"
check_expired_holds

section "A show that has started"
# Opt-in: these rows add a 30-minute show that starts now to today's list of a
# theatre, which a reviewer would then see on the site.
if [ "${SMOKE_STARTED_SHOW:-}" = "1" ]; then
	check_started_show
else
	skip_started_show "set SMOKE_STARTED_SHOW=1 to run (adds a show that starts now to today's list)"
fi

summary
if [ "$failed" -gt 0 ]; then
	exit 1
fi
