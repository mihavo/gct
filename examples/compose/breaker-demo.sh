#!/usr/bin/env bash
set -euo pipefail

cd "$(dirname "$0")"

GATE_URL="http://localhost:8080"
ISSUER_URL="http://localhost:9090"
ROUTE="orders"
ROUTE_PATH="/orders/"
CLIENT_NAME="breaker-demo"
MAX_ATTEMPTS=10

key=""
orders_stopped=0
workdir="$(mktemp -d)"

say() {
	printf '==> %s\n' "$*"
}

fail() {
	printf 'error: %s\n' "$*" >&2
	exit 1
}

cleanup() {
	rc=$?
	trap - EXIT INT TERM
	if [ "$orders_stopped" -eq 1 ]; then
		say "starting $ROUTE again"
		docker compose start "$ROUTE" >/dev/null 2>&1 || printf 'error: could not start %s, run: docker compose start %s\n' "$ROUTE" "$ROUTE" >&2
	fi
	if [ -n "$key" ]; then
		hash="$(printf %s "$key" | shasum -a 256 | cut -d' ' -f1)"
		docker compose exec -T redis redis-cli DEL "auth:$hash" >/dev/null 2>&1 || printf 'error: could not delete the demo API key from redis\n' >&2
	fi
	rm -rf "$workdir"
	exit "$rc"
}
trap cleanup EXIT
trap 'exit 130' INT TERM

running="$(docker compose ps --status running --services 2>/dev/null || true)"
for service in gate issuer redis "$ROUTE"; do
	if ! printf '%s\n' "$running" | grep -qx "$service"; then
		fail "the compose stack is not running ($service is down); start it with: docker compose up -d --build"
	fi
done

gate_log() {
	docker compose run --rm --no-deps -T --entrypoint "$1" logs-init "${@:2}" 2>/dev/null
}

say "creating an API key for $CLIENT_NAME"
key="$(docker compose run --rm -T apikey "$CLIENT_NAME" 2>"$workdir/apikey.err")" || {
	cat "$workdir/apikey.err" >&2
	fail "could not create an API key"
}
[ -n "$key" ] || fail "the apikey service printed no key"

say "exchanging it for a token at the issuer"
token="$(curl -fsS --max-time 5 -X POST -H "X-API-Key: $key" "$ISSUER_URL/token" | jq -r '.token')"
[ -n "$token" ] && [ "$token" != "null" ] || fail "the issuer returned no token"

status=""
retry_after=""

request() {
	: >"$workdir/headers"
	status="$(curl -sS --max-time 10 -o "$workdir/body" -D "$workdir/headers" -w '%{http_code}' \
		-H "Authorization: Bearer $token" "$GATE_URL$ROUTE_PATH" || true)"
	retry_after="$(grep -i '^retry-after:' "$workdir/headers" | tr -d '\r' | awk '{print $2}' || true)"
	if [ -n "$retry_after" ]; then
		printf '    GET %s -> %s, Retry-After: %s, %s\n' "$ROUTE_PATH" "$status" "$retry_after" "$(cat "$workdir/body")"
	elif [ "$status" = "200" ]; then
		printf '    GET %s -> %s from the %s upstream\n' "$ROUTE_PATH" "$status" "$ROUTE"
	else
		printf '    GET %s -> %s, %s\n' "$ROUTE_PATH" "$status" "$(cat "$workdir/body")"
	fi
}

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
	say "the breaker is still open from an earlier run; waiting ${retry_after}s"
	sleep $((retry_after + 1))
done
log_start="$(gate_log wc -l /logs/gate.log | awk '{print $1}')"
say "closed: $ROUTE answers through the gate"

say "stopping $ROUTE"
orders_stopped=1
docker compose stop "$ROUTE" >/dev/null 2>&1

say "sending requests until the breaker opens"
attempt=0
while :; do
	attempt=$((attempt + 1))
	[ "$attempt" -le "$MAX_ATTEMPTS" ] || fail "the breaker did not open after $MAX_ATTEMPTS requests"
	request
	if [ "$status" = "503" ] && [ -n "$retry_after" ]; then
		break
	fi
	sleep 0.5
done
open_duration="$retry_after"

say "open: the gate rejects requests without calling $ROUTE; waiting out the open duration of ${open_duration}s"
sleep $((open_duration + 1))

say "starting $ROUTE"
docker compose start "$ROUTE" >/dev/null 2>&1
orders_stopped=0
ready=0
for _ in $(seq 1 20); do
	if docker compose exec -T redis wget -qO- "http://$ROUTE:80/" >/dev/null 2>&1; then
		ready=1
		break
	fi
	sleep 0.5
done
[ "$ready" -eq 1 ] || fail "$ROUTE did not answer after it started"

say "half-open: the next request is the probe"
attempt=0
while :; do
	attempt=$((attempt + 1))
	[ "$attempt" -le "$MAX_ATTEMPTS" ] || fail "the breaker did not close after $MAX_ATTEMPTS requests"
	request
	if [ "$status" = "200" ]; then
		break
	fi
	if [ -n "$retry_after" ]; then
		sleep $((retry_after + 1))
	else
		sleep 1
	fi
done

say "closed: $ROUTE answers through the gate again"

say "gate log since the demo started"
gate_log tail -n "+$((log_start + 1))" /logs/gate.log \
	| grep 'circuit breaker state changed' \
	| grep "route=$ROUTE" >"$workdir/changes" || true
sed 's/^/    /' "$workdir/changes"

sequence="$(sed -n 's/.* to=\([a-z-]*\).*/\1/p' "$workdir/changes" | tr '\n' ' ')"
[ "$sequence" = "open half-open closed " ] || fail "expected the breaker to go open, half-open, closed; the log shows: ${sequence:-nothing}"

say "the breaker went closed, open, half-open and closed"
