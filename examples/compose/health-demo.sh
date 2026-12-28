#!/usr/bin/env bash
set -euo pipefail
unset CDPATH

script="$0"
while [ -L "$script" ]; do
	link_dir="$(cd -P "$(dirname "$script")" && pwd)"
	script="$(readlink "$script")"
	case "$script" in
	/*) ;;
	*) script="$link_dir/$script" ;;
	esac
done
cd -P "$(dirname "$script")"

GATE_URL="http://localhost:8080"
ISSUER_URL="http://localhost:9090"
ROUTE="orders"
ROUTE_PATH="/orders/"
CLIENT_NAME="health-demo-$$"
WAIT_LIMIT=40
DELETE_KEYS_BY_OWNER="local n = 0
for _, k in ipairs(redis.call('KEYS', 'auth:*')) do
	if redis.call('GET', k) == ARGV[1] then
		redis.call('DEL', k)
		n = n + 1
	end
end
return n"

key_requested=0
apikey_container="gct-demo-health-demo-apikey-$$"
orders_stopped=0
checker_stopped=0
sleep_pid=""
workdir=""

say() {
	printf '==> %s\n' "$*"
}

note() {
	printf '%s\n' "$*" >&2 2>/dev/null || true
}

fail() {
	trap '' HUP INT QUIT TERM PIPE
	note "error: $*"
	exit 1
}

detached() {
	set -m
	"$@" </dev/null &
	set +m
	wait "$!"
}

cleanup() {
	trap '' HUP INT QUIT TERM PIPE
	rc=$1
	cleanup_failed=0
	set +e
	trap - EXIT
	exec >/dev/null
	printf '\n'
	if [ -n "$sleep_pid" ]; then
		kill "$sleep_pid" >/dev/null 2>&1
	fi
	restored=""
	if [ "$orders_stopped" -eq 1 ]; then
		if detached docker compose restart "$ROUTE" >/dev/null 2>&1; then
			restored="started"
		else
			restored="failed"
		fi
	fi
	checker_restored=""
	if [ "$checker_stopped" -eq 1 ]; then
		if detached docker compose restart checker >/dev/null 2>&1; then
			checker_restored="started"
		else
			checker_restored="failed"
		fi
	fi
	deleted=""
	if [ "$key_requested" -eq 1 ]; then
		for _ in $(seq 1 50); do
			[ "$(docker inspect -f '{{.State.Status}}' "$apikey_container" 2>/dev/null)" = "running" ] || break
			sleep 0.1
		done
		detached docker rm -f "$apikey_container" >/dev/null 2>&1
		detached docker compose exec -T redis redis-cli EVAL "$DELETE_KEYS_BY_OWNER" 0 "$CLIENT_NAME" >"$workdir/deleted" 2>/dev/null
		deleted="$(tr -d '\r\n' <"$workdir/deleted")"
		case "$deleted" in
		*[!0-9]*) deleted="" ;;
		esac
	fi
	if [ -n "$workdir" ]; then
		rm -rf "$workdir"
	fi
	case "$restored" in
	started) note "==> started $ROUTE again" ;;
	failed)
		note "error: could not start $ROUTE again; run: docker compose start $ROUTE"
		cleanup_failed=1
		;;
	esac
	case "$checker_restored" in
	started) note "==> started the checker again" ;;
	failed)
		note "error: could not start the checker again; run: docker compose start checker"
		cleanup_failed=1
		;;
	esac
	if [ "$key_requested" -eq 1 ]; then
		case "$deleted" in
		"")
			note "error: could not delete the $CLIENT_NAME API key from redis"
			cleanup_failed=1
			;;
		0) ;;
		*) note "==> deleted the $CLIENT_NAME API key from redis" ;;
		esac
	fi
	if [ "$cleanup_failed" -eq 1 ] && [ "$rc" -eq 0 ]; then
		rc=1
	fi
	exit "$rc"
}
trap 'cleanup $?' EXIT
trap 'cleanup 129' HUP
trap 'cleanup 130' INT
trap 'cleanup 131' QUIT
trap 'cleanup 143' TERM
trap 'cleanup 141' PIPE

for tool in docker curl jq; do
	command -v "$tool" >/dev/null 2>&1 || fail "$tool is not installed or not on PATH"
done

workdir="$(mktemp -d)"

pause() {
	sleep "$1" &
	sleep_pid=$!
	wait "$sleep_pid"
	sleep_pid=""
}

running="$(docker compose ps --status running --services 2>"$workdir/ps.err")" || {
	note "$(cat "$workdir/ps.err")"
	fail "docker compose could not list the stack's services"
}
missing=""
for service in gate issuer redis checker tailer "$ROUTE"; do
	if ! grep -qx "$service" <<<"$running"; then
		missing="$missing $service"
	fi
done
if [ -z "$running" ]; then
	fail "the compose stack is not running; start it with: docker compose up -d --build"
fi
if [ -n "$missing" ]; then
	fail "these services are not running:$missing; start them with: docker compose start$missing; if one stops again, see why with: docker compose logs$missing"
fi

apikey_image="$(docker compose --profile tools config --format json 2>"$workdir/config.err" | jq -r '.services.apikey.image // (.name + "-apikey")')" || {
	note "$(cat "$workdir/config.err")"
	fail "could not read the compose config"
}
docker image inspect "$apikey_image" >/dev/null 2>&1 || fail "the apikey image $apikey_image is missing; build it with: docker compose --profile tools build apikey"

copy_gate_log() {
	docker compose cp gate:/logs/gate.log "$workdir/gate.log" </dev/null >/dev/null 2>"$workdir/gate_log.err" || {
		note "$(cat "$workdir/gate_log.err")"
		fail "could not read /logs/gate.log in the gate's container"
	}
}

gate_log_lines() {
	copy_gate_log
	wc -l <"$workdir/gate.log" | tr -d ' '
}

route_lines() {
	tail -n "+$(($1 + 1))" "$workdir/gate.log" | grep -E "^[^ ]+ [^ ]+ [A-Z]+ $2 route=$ROUTE( |$)" || true
}

checker_health() {
	docker compose exec -T redis wget -qO- -T 5 http://checker:9091/health </dev/null 2>/dev/null |
		jq -r --arg name "$ROUTE" '.targets[] | select(.name == $name) | .health' 2>/dev/null || true
}

say "creating an API key for $CLIENT_NAME"
key_requested=1
key="$(docker compose run --rm --no-deps -T --name "$apikey_container" apikey "$CLIENT_NAME" </dev/null 2>"$workdir/apikey.err")" || {
	note "$(cat "$workdir/apikey.err")"
	fail "could not create an API key"
}
[ -n "$key" ] || fail "the apikey service printed no key"
printf 'X-API-Key: %s\n' "$key" >"$workdir/apikey-header"

say "exchanging it for a token at the issuer"
token_status="$(curl -sS --max-time 5 -o "$workdir/token.json" -w '%{http_code}' -X POST \
	-H @"$workdir/apikey-header" "$ISSUER_URL/token" 2>"$workdir/token.err")" || fail "could not reach the issuer at $ISSUER_URL: $(cat "$workdir/token.err")"
[ "$token_status" = "201" ] || fail "the issuer answered $token_status: $(cat "$workdir/token.json")"
token="$(jq -r '.token // empty' "$workdir/token.json" 2>"$workdir/jq.err")" || fail "could not read the issuer's answer: $(cat "$workdir/jq.err"); answer: $(cat "$workdir/token.json")"
[ -n "$token" ] || fail "the issuer's answer has no token"
printf 'Authorization: Bearer %s\n' "$token" >"$workdir/auth-header"

status=""
retry_after=""

request() {
	: >"$workdir/headers"
	: >"$workdir/body"
	status="$(curl -sS --max-time 10 -o "$workdir/body" -D "$workdir/headers" -w '%{http_code}' \
		-H @"$workdir/auth-header" "$GATE_URL$ROUTE_PATH" 2>"$workdir/curl.err")" || status="000"
	retry_after="$(grep -i '^retry-after:' "$workdir/headers" | tr -d '\r' | awk '{print $2}' || true)"
	if [ "$status" = "000" ]; then
		printf '    GET %s -> no complete answer, %s\n' "$ROUTE_PATH" "$(cat "$workdir/curl.err")"
	elif [ -n "$retry_after" ]; then
		printf '    GET %s -> %s, Retry-After: %s, %s\n' "$ROUTE_PATH" "$status" "$retry_after" "$(cat "$workdir/body")"
	elif [ "$status" = "200" ]; then
		printf '    GET %s -> %s from the %s upstream\n' "$ROUTE_PATH" "$status" "$ROUTE"
	else
		printf '    GET %s -> %s, %s\n' "$ROUTE_PATH" "$status" "$(cat "$workdir/body")"
	fi
}

stop_orders() {
	say "stopping $ROUTE and sending no requests"
	orders_stopped=1
	docker compose stop "$ROUTE" >/dev/null 2>"$workdir/stop.err" || {
		note "$(cat "$workdir/stop.err")"
		fail "could not stop $ROUTE"
	}
}

start_orders() {
	say "starting $ROUTE"
	docker compose start "$ROUTE" >/dev/null 2>"$workdir/start.err" || {
		note "$(cat "$workdir/start.err")"
		fail "could not start $ROUTE"
	}
	orders_stopped=0
	for _ in $(seq 1 20); do
		if docker compose exec -T redis wget -qO- -T 2 "http://$ROUTE:80/" </dev/null >/dev/null 2>&1; then
			return
		fi
		pause 0.5
	done
	fail "$ROUTE did not answer after it started"
}

wait_until_unhealthy() {
	since=$1
	deadline=$((SECONDS + WAIT_LIMIT))
	while :; do
		copy_gate_log
		line="$(route_lines "$since" "route is unhealthy")"
		[ -z "$line" ] || break
		[ "$SECONDS" -lt "$deadline" ] || fail "the gate did not log that $ROUTE is unhealthy within ${WAIT_LIMIT}s; check that the checker is running, checker_url in gate.yml and the $ROUTE target in checker.yml"
		pause 1
	done
	printf '    %s\n' "$line"
}

expect_rejected() {
	request
	[ "$status" = "503" ] && [ -n "$retry_after" ] || fail "expected 503 with Retry-After from $ROUTE_PATH while $ROUTE is unhealthy, got $status"
	poll_interval="$retry_after"
}

wait_until_forwarded() {
	limit=$1
	rejected=0
	rejected_at=0
	deadline=$((SECONDS + limit))
	while :; do
		sent_at=$SECONDS
		request
		answered_at=$SECONDS
		if [ "$status" = "200" ]; then
			[ "$answered_at" -le "$deadline" ] || fail "$ROUTE_PATH answered 200, but only after the limit of ${limit}s"
			return 0
		fi
		[ "$status" = "503" ] && [ -n "$retry_after" ] || fail "expected 200 or a 503 with Retry-After from $ROUTE_PATH while $ROUTE is up, got $status"
		rejected=$((rejected + 1))
		rejected_at=$sent_at
		[ "$answered_at" -lt "$deadline" ] || fail "$ROUTE_PATH did not answer 200 within ${limit}s"
		delay="${2:-$retry_after}"
		remaining=$((deadline - answered_at))
		[ "$delay" -lt "$remaining" ] || delay=$((remaining > 1 ? remaining - 1 : 1))
		pause "$delay"
	done
}

started_at() {
	docker inspect -f '{{.State.StartedAt}}' "$(docker compose ps -q "$1")" 2>/dev/null || true
}

expect_same_gate() {
	[ "$(started_at gate)" = "$gate_started" ] || fail "the gate restarted during the run, so it lost the health it knew; run the demo again"
}

expect_no_failed_request() {
	copy_gate_log
	failed="$(tail -n "+$(($1 + 1))" "$workdir/gate.log" | sed "/ route is unhealthy route=$ROUTE/q" | grep -E " Request Details: .* path=\"?/$ROUTE(/.*)?\"? status=5" || true)"
	[ -z "$failed" ] || fail "another client's request to $ROUTE failed before the gate knew that $ROUTE is down; run the demo again without other requests. The log shows: $failed"
}

expect_healthy_logged() {
	expect_same_gate
	copy_gate_log
	[ -n "$(route_lines "$1" "route is healthy")" ] || fail "$ROUTE_PATH answered 200, but the gate did not log that $ROUTE is healthy; check that the checker is still running"
}

expect_breaker_closed() {
	copy_gate_log
	changes="$(route_lines "$log_start" "circuit breaker state changed")"
	[ -z "$changes" ] || fail "expected the $ROUTE breaker to stay closed; the log shows: $changes"
}

fail_tailer_stopped() {
	fail "the tailer stopped during the run; see why with: docker compose logs tailer, and start it again with: docker compose start tailer"
}

copy_tailer_output() {
	docker compose logs --no-log-prefix --no-color --since "$1" tailer </dev/null >"$workdir/tailer.out" 2>"$workdir/tailer.err" || {
		note "$(cat "$workdir/tailer.err")"
		fail "could not read what the tailer printed"
	}
}

copy_checker_log() {
	docker compose cp checker:/logs/checker.log "$workdir/checker.log" </dev/null >/dev/null 2>"$workdir/checker_log.err" || {
		note "$(cat "$workdir/checker_log.err")"
		fail "could not read /logs/checker.log in the checker's container; check LOG_FILE in compose.yaml"
	}
}

checker_log_lines() {
	copy_checker_log
	wc -l <"$workdir/checker.log" | tr -d ' '
}

failed_row() {
	tail -n "+$(($1 + 1))" "$workdir/checker.log" | awk -v route="$ROUTE" '
		/^round at / { round = $0; rounds++; next }
		rounds > 1 && !found && $1 == route && $2 ~ /^(-|[0-9]+)$/ && $3 ~ /^[0-9]+$/ && $4 ~ /^(FAIL|TIMEOUT|UNREACHABLE|INVALID|ERROR)$/ {
			print round
			print
			found = 1
		}
	'
}

tailer_shows() {
	[ -n "$2" ] || return 1
	while IFS= read -r wanted; do
		grep -Fxq -- "[$1] $wanted" "$workdir/tailer.out" || return 1
	done <<<"$2"
}

wait_until_tailer_shows() {
	deadline=$((SECONDS + WAIT_LIMIT))
	while :; do
		tailer_now="$(started_at tailer)"
		copy_checker_log
		checker_rows="$(failed_row "$2")"
		copy_tailer_output "$1"
		unseen=""
		tailer_shows checker "$checker_rows" || unseen="the checker's failed result for $ROUTE"
		tailer_shows gate "$3" || unseen="${unseen:+$unseen or }the gate's line about $ROUTE"
		[ -n "$unseen" ] || break
		[ -n "$tailer_now" ] || fail_tailer_stopped
		[ "$tailer_now" = "$tailer_started" ] || fail "the tailer restarted during the run, so it missed lines; run the demo again"
		if [ "$SECONDS" -ge "$deadline" ]; then
			[ -n "$checker_rows" ] || fail "the gate noticed that $ROUTE is down, but the checker wrote no failed result for $ROUTE to /logs/checker.log within ${WAIT_LIMIT}s; check that the checker is running, and LOG_FILE in compose.yaml"
			fail "the gate noticed that $ROUTE is down, but the tailer did not show $unseen within ${WAIT_LIMIT}s; check the sources in tailer.yml and the tailer's output: docker compose logs tailer"
		fi
		pause 1
	done
	printf '%s\n' "$checker_rows" | sed 's/^/    [checker] /'
	printf '    [gate] %s\n' "$3"
}

say "checking that the checker reports $ROUTE as healthy"
deadline=$((SECONDS + WAIT_LIMIT))
while :; do
	health="$(checker_health)"
	[ "$health" != "healthy" ] || break
	[ "$SECONDS" -lt "$deadline" ] || fail "the checker did not report $ROUTE as healthy within ${WAIT_LIMIT}s; its last answer: ${health:-none}"
	pause 1
done

say "checking that $ROUTE answers through the gate"
wait_until_forwarded "$WAIT_LIMIT"
log_start="$(gate_log_lines)"
gate_started="$(started_at gate)"
[ -n "$gate_started" ] || fail "could not read when the gate's container started"
tailer_started="$(started_at tailer)"
[ -n "$tailer_started" ] || fail_tailer_stopped

stop_orders
orders_stopped_at="$(docker inspect -f '{{.State.FinishedAt}}' "$(docker compose ps -aq "$ROUTE")" 2>/dev/null)" || fail "could not read when the $ROUTE container stopped"
checker_log_start="$(checker_log_lines)"
wait_until_unhealthy "$log_start"
gate_line="$line"
expect_no_failed_request "$log_start"
say "the gate knows that $ROUTE is down before any request failed"
expect_rejected
expect_breaker_closed
say "rejected for health: the breaker is still closed"

say "checking that the tailer shows what the checker and the gate wrote about it"
wait_until_tailer_shows "$orders_stopped_at" "$checker_log_start" "$gate_line"
say "the tailer shows the checker's failed result and the gate's reaction"

first_stop="$(gate_log_lines)"
start_orders
say "waiting until the gate learns that $ROUTE is back"
wait_until_forwarded "$WAIT_LIMIT"
expect_healthy_logged "$first_stop"
say "healthy: $ROUTE answers through the gate again"

second_stop="$(gate_log_lines)"
stop_orders
wait_until_unhealthy "$second_stop"
expect_no_failed_request "$second_stop"
expect_rejected

say "stopping the checker, so that the gate gets no new answer"
checker_stopped=1
stop_began=$SECONDS
docker compose stop checker >/dev/null 2>"$workdir/stop.err" || {
	note "$(cat "$workdir/stop.err")"
	fail "could not stop the checker"
}
stop_ended=$SECONDS
start_orders
max_age=$((3 * poll_interval))
say "$ROUTE is up, but the gate trusts the checker's last answer until it is ${max_age}s old"
wait_until_forwarded $((max_age + 10)) 1
forwarded_at=$sent_at
expect_same_gate
[ "$rejected" -gt 0 ] || fail "the checker's last answer was already too old when $ROUTE was up again, so the gate turned nothing away; run the demo again, and if it happens again, raise health_poll_interval in gate.yml"
[ $((forwarded_at - stop_began)) -ge $((max_age - poll_interval - 1)) ] || fail "the gate forwarded $((forwarded_at - stop_began))s after the checker began to stop, before the last answer was ${max_age}s old"
[ $((rejected_at - stop_ended)) -le $((max_age + 1)) ] || fail "the gate still rejected $((rejected_at - stop_ended))s after the checker stopped, although the last answer was more than ${max_age}s old"
running="$(docker compose ps --status running --services 2>"$workdir/ps.err")" || {
	note "$(cat "$workdir/ps.err")"
	fail "docker compose could not list the stack's services"
}
! grep -qx checker <<<"$running" || fail "expected the checker to be stopped, but it is running"
grep -qx tailer <<<"$running" || fail_tailer_stopped
say "forwarded $((forwarded_at - stop_ended))s after the checker stopped: the last answer is too old, so the gate works as if there were no checker"

expect_breaker_closed
say "health changes in the gate log since $ROUTE was first stopped"
route_lines "$log_start" "route (is healthy|is unhealthy|health is unknown)" | sed -n '/ route is unhealthy /,$p' >"$workdir/changes"
sed 's/^/    /' "$workdir/changes"

sequence="$(sed -n -e 's/.* route is \([a-z]*\) .*/\1/p' -e 's/.* route health is unknown .*/unknown/p' "$workdir/changes" | tr '\n' ' ')"
[ "$sequence" = "unhealthy healthy unhealthy " ] || fail "expected $ROUTE to go unhealthy, healthy, unhealthy; the log shows: ${sequence:-nothing}"

say "the gate followed the checker's health, and its breaker stayed closed"
trap '' HUP INT QUIT TERM PIPE
