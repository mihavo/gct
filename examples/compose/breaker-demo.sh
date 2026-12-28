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
CLIENT_NAME="breaker-demo-$$"
MAX_ATTEMPTS=10
DELETE_KEYS_BY_OWNER="local n = 0
for _, k in ipairs(redis.call('KEYS', 'auth:*')) do
	if redis.call('GET', k) == ARGV[1] then
		redis.call('DEL', k)
		n = n + 1
	end
end
return n"

key_requested=0
apikey_container="gct-demo-breaker-demo-apikey-$$"
log_container="gct-demo-breaker-demo-log-$$"
orders_stopped=0
checker_stopped=0
breaker_dirty=0
open_duration=""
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

configured_open_duration() {
	value="$(awk -v route="$ROUTE" '
		/^[[:space:]]*- name:/ { name = $3; gsub(/"/, "", name) }
		name == route && /proxy_breaker_open_duration:/ { value = $2; gsub(/"/, "", value); print value; exit }
	' gate.yml 2>/dev/null)"
	digits="$(printf '%s' "$value" | tr -dc '0-9')"
	if [ -z "$value" ]; then
		value="30s"
	elif [ -n "$digits" ]; then
		case "$digits" in
		*[!0]*) ;;
		*) value="30s" ;;
		esac
	fi
	printf '%s\n' "$value"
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
	detached docker rm -f "$log_container" >/dev/null 2>&1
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
	if [ "$breaker_dirty" -eq 1 ] && [ "$restored" != "failed" ]; then
		duration="$open_duration"
		if [ -n "$duration" ]; then
			duration="${duration}s"
		else
			duration="$(configured_open_duration)"
		fi
		note "note: the gate's $ROUTE breaker may stay open for up to $duration, or keep its counted failures, until the next request to $ROUTE_PATH through the gate"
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
for service in gate issuer redis "$ROUTE"; do
	if ! grep -qx "$service" <<<"$running"; then
		missing="$missing $service"
	fi
done
if [ -z "$running" ]; then
	fail "the compose stack is not running; start it with: docker compose up -d --build"
fi
if [ -n "$missing" ]; then
	fail "these services are not running:$missing; start them with: docker compose start$missing"
fi

apikey_image="$(docker compose --profile tools config --format json 2>"$workdir/config.err" | jq -r '.services.apikey.image // (.name + "-apikey")')" || {
	note "$(cat "$workdir/config.err")"
	fail "could not read the compose config"
}
docker image inspect "$apikey_image" >/dev/null 2>&1 || fail "the apikey image $apikey_image is missing; build it with: docker compose --profile tools build apikey"

gate_log() {
	docker compose run --rm --no-deps -T --name "$log_container" --entrypoint "$1" logs-init "${@:2}" </dev/null 2>"$workdir/gate_log.err"
}

gate_log_failed() {
	note "$(cat "$workdir/gate_log.err")"
	fail "could not read /logs/gate.log in the logs volume"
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

if grep -qx checker <<<"$running"; then
	say "stopping the checker, so that only the breaker rejects requests"
	checker_stopped=1
	docker compose stop checker >/dev/null 2>"$workdir/stop.err" || {
		note "$(cat "$workdir/stop.err")"
		fail "could not stop the checker"
	}
fi

say "checking that the breaker is closed while $ROUTE is up"
attempt=0
while :; do
	attempt=$((attempt + 1))
	[ "$attempt" -le "$MAX_ATTEMPTS" ] || fail "$ROUTE_PATH did not answer 200 after $MAX_ATTEMPTS requests"
	request
	if [ "$status" = "200" ]; then
		break
	fi
	[ -n "$retry_after" ] || fail "expected 200 from $ROUTE_PATH while $ROUTE is up, got $status"
	say "the gate still rejects requests to $ROUTE from before this run; waiting ${retry_after}s"
	pause $((retry_after + 1))
done
log_start="$(gate_log wc -l /logs/gate.log)" || gate_log_failed
log_start="$(awk '{print $1}' <<<"$log_start")"
say "closed: $ROUTE answers through the gate"

say "stopping $ROUTE"
orders_stopped=1
docker compose stop "$ROUTE" >/dev/null 2>"$workdir/stop.err" || {
	note "$(cat "$workdir/stop.err")"
	fail "could not stop $ROUTE"
}

say "sending requests until the breaker opens"
attempt=0
while :; do
	attempt=$((attempt + 1))
	[ "$attempt" -le "$MAX_ATTEMPTS" ] || fail "the breaker did not open after $MAX_ATTEMPTS requests"
	breaker_dirty=1
	request
	if [ "$status" = "503" ] && [ -n "$retry_after" ]; then
		break
	fi
	pause 0.5
done
open_duration="$retry_after"

say "open: the gate rejects requests without calling $ROUTE; waiting out the open duration of ${open_duration}s"
pause $((open_duration + 1))

say "starting $ROUTE"
docker compose start "$ROUTE" >/dev/null 2>"$workdir/start.err" || {
	note "$(cat "$workdir/start.err")"
	fail "could not start $ROUTE"
}
orders_stopped=0
ready=0
for _ in $(seq 1 20); do
	if docker compose exec -T redis wget -qO- "http://$ROUTE:80/" </dev/null >/dev/null 2>&1; then
		ready=1
		break
	fi
	pause 0.5
done
[ "$ready" -eq 1 ] || fail "$ROUTE did not answer after it started"

say "half-open: the next request is the probe"
attempt=0
while :; do
	attempt=$((attempt + 1))
	[ "$attempt" -le "$MAX_ATTEMPTS" ] || fail "the breaker did not close after $MAX_ATTEMPTS requests"
	request
	if [ "$status" = "200" ]; then
		breaker_dirty=0
		break
	fi
	if [ -n "$retry_after" ]; then
		pause $((retry_after + 1))
	else
		pause 1
	fi
done

say "closed: $ROUTE answers through the gate again"

say "gate log since the demo started"
gate_log tail -n "+$((log_start + 1))" /logs/gate.log >"$workdir/gate.log" || gate_log_failed
grep 'circuit breaker state changed' "$workdir/gate.log" | grep -E "route=$ROUTE( |$)" >"$workdir/changes" || true
sed 's/^/    /' "$workdir/changes"

sequence="$(sed -n 's/.* from=\([a-z-]*\) to=\([a-z-]*\).*/\1>\2/p' "$workdir/changes" | tr '\n' ' ')"
[ "$sequence" = "closed>open open>half-open half-open>closed " ] || fail "expected the breaker to go closed>open, open>half-open, half-open>closed; the log shows: ${sequence:-nothing}"

say "the breaker went closed, open, half-open and closed"
trap '' HUP INT QUIT TERM PIPE
