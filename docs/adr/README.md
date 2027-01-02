# Architecture decision records

Each file records one design decision of gct: what was chosen, why, and what was rejected.

A record is not rewritten after it is accepted. When a later decision changes it, the new record says so and the old record's status line links to it. A number identifies a record for good and is never reused. A record that is split later keeps its number for the first part and the other parts take new numbers, so number order and date order can differ. The tables below are sorted by date.

Every record has a Component line. A record that touches two components appears under both. New records start from [template.md](template.md) and take the next free number.

## gateway

Routing, proxying, middleware and request handling in the gateway.

| No. | Decision | Status | Date |
| --- | --- | --- | --- |
| 0005 | [Routing table is a slice sorted longest-prefix-first](0005-routing-table-is-a-slice-sorted-longest-prefix-first.md) | Accepted | 2026-10-05 |
| 0006 | [Prefix matching respects segment boundaries](0006-prefix-matching-respects-segment-boundaries.md) | Accepted | 2026-10-05 |
| 0008 | [Config path from `GATE_CONFIG_PATH`, falling back to `./configs/gate.yml`](0008-config-path-from-gate-config-path-falling-back-to-configs.md) | Accepted | 2026-10-05 |
| 0009 | [Gate owns lifecycle, Handler owns requests](0009-gate-owns-lifecycle-handler-owns-requests.md) | Accepted | 2026-10-14 |
| 0010 | [Gate fields exported](0010-gate-fields-exported.md) | Accepted | 2026-10-14 |
| 0011 | [JSON error responses via `internal/core/json`](0011-json-error-responses-via-internal-core-json.md) | Accepted | 2026-10-14 |
| 0012 | [Strip the route prefix, and send it in `X-Forwarded-Prefix`](0012-strip-the-route-prefix-and-send-it-in-x-forwarded-prefix.md) | Accepted | 2026-10-16 |
| 0013 | [One `httputil.ReverseProxy` per route, built at startup, using `Rewrite`](0013-one-httputil-reverseproxy-per-route-built-at-startup-using.md) | Accepted | 2026-10-16 |
| 0014 | [Request ID is a stdlib `uuid.New()` (v7), carried in the request context](0014-request-id-is-a-stdlib-uuid-new-v7-carried-in-the-request.md) | Accepted (amended) | 2026-10-17 |
| 0015 | [Logging outermost, recovery directly inside it](0015-logging-outermost-recovery-directly-inside-it.md) | Accepted | 2026-10-18 |
| 0016 | [Graceful shutdown in `main` with an 8 s limit](0016-graceful-shutdown-in-main-with-an-8-s-limit.md) | Accepted | 2026-10-18 |
| 0017 | [Middleware as an exported interface with `Process`, applied by `Chain`](0017-middleware-as-an-exported-interface-with-process-applied-by.md) | Accepted | 2026-10-18 |
| 0078 | [The limiter runs innermost in the chain](0078-the-limiter-runs-innermost-in-the-chain.md) | Accepted | 2026-10-31 |
| 0084 | [Each route has its own transport with a response header timeout](0084-each-route-has-its-own-transport-with-a-header-timeout.md) | Accepted | 2026-12-06 |
| 0085 | [A route without a timeout gets 10 s](0085-a-route-without-a-timeout-gets-10-s.md) | Accepted | 2026-12-06 |
| 0086 | [An upstream timeout answers 504](0086-an-upstream-timeout-answers-504.md) | Accepted | 2026-12-06 |
| 0087 | [Retry GET and HEAD on refused connections only](0087-retry-get-and-head-on-refused-connections-only.md) | Accepted | 2026-12-06 |
| 0088 | [Retries are set per route with two settings](0088-retries-are-set-per-route-with-two-settings.md) | Accepted (amended) | 2026-12-06 |
| 0089 | [The breaker trips on consecutive failures](0089-the-breaker-trips-on-consecutive-failures.md) | Accepted | 2026-12-15 |
| 0090 | [The breaker ignores results from before its last state change](0090-the-breaker-ignores-results-from-before-its-last-state-change.md) | Accepted | 2026-12-19 |
| 0095 | [The breaker counts transport errors and 503 as failures](0095-the-breaker-counts-transport-errors-and-503-as-failures.md) | Accepted | 2026-12-19 |
| 0096 | [A client disconnect is an ignored breaker result](0096-a-client-disconnect-is-an-ignored-breaker-result.md) | Accepted | 2026-12-19 |
| 0097 | [The breaker is set per route with a default](0097-the-breaker-is-set-per-route-with-a-default.md) | Accepted | 2026-12-19 |
| 0098 | [The breaker defaults to 5 failures and 30 s open](0098-the-breaker-defaults-to-5-failures-and-30-s-open.md) | Accepted | 2026-12-19 |
| 0100 | [An ignored probe retires its ticket when it frees the slot](0100-an-ignored-probe-retires-its-ticket-when-it-frees-the-slot.md) | Accepted | 2026-12-19 |
| 0101 | [The breaker treats an unknown result as ignored](0101-the-breaker-treats-an-unknown-result-as-ignored.md) | Accepted | 2026-12-19 |
| 0102 | [A breaker result's zero value means not set](0102-a-breaker-result-s-zero-value-means-not-set.md) | Accepted | 2026-12-19 |
| 0103 | [The breaker type is unexported](0103-the-breaker-type-is-unexported.md) | Accepted | 2026-12-19 |
| 0110 | [The breaker settings are named proxy_breaker_*](0110-the-breaker-settings-are-named-proxy-breaker.md) | Accepted | 2026-12-20 |
| 0111 | [A zero breaker setting means the default, and a negative one fails startup](0111-a-zero-breaker-setting-means-the-default-and-a-negative-one-fails-startup.md) | Accepted | 2026-12-20 |
| 0113 | [An open breaker answers 503 with Retry-After from the route's open duration](0113-an-open-breaker-answers-503-with-retry-after.md) | Accepted | 2026-12-20 |
| 0114 | [The breaker reports state changes through a callback passed to newBreaker](0114-the-breaker-reports-state-changes-through-a-callback.md) | Accepted | 2026-12-20 |
| 0115 | [The breaker calls onChange while holding its lock](0115-the-breaker-calls-onchange-while-holding-its-lock.md) | Accepted | 2026-12-20 |
| 0116 | [onChange fires only when the breaker's state differs](0116-onchange-fires-only-when-the-breaker-state-differs.md) | Accepted | 2026-12-20 |
| 0117 | [newBreaker rejects a nil onChange](0117-newbreaker-rejects-a-nil-onchange.md) | Accepted | 2026-12-20 |
| 0118 | [Only a canceled request context makes an error ignored](0118-only-a-canceled-request-context-makes-an-error-ignored.md) | Accepted | 2026-12-21 |
| 0119 | [A request the breaker rejects is not logged](0119-a-request-the-breaker-rejects-is-not-logged.md) | Accepted | 2026-12-21 |
| 0121 | [A gateway 502 and a breaker 503 share one error body](0121-a-gateway-502-and-a-breaker-503-share-one-error-body.md) | Accepted (amended) | 2026-12-21 |
| 0122 | [The gate polls the checker for upstream health over HTTP](0122-the-gate-polls-the-checker-for-health-over-http.md) | Accepted | 2026-12-22 |
| 0123 | [A request for an unhealthy upstream gets 503 without calling it](0123-an-unhealthy-upstream-gets-503-without-being-called.md) | Accepted | 2026-12-22 |
| 0124 | [The gate forwards when it has no fresh health answer](0124-the-gate-forwards-when-it-has-no-fresh-health-answer.md) | Accepted | 2026-12-22 |
| 0125 | [The max age of a health answer is three poll intervals](0125-the-max-age-of-a-health-answer-is-three-poll-intervals.md) | Accepted | 2026-12-22 |
| 0127 | [A route finds its health target by name](0127-a-route-finds-its-health-target-by-name.md) | Accepted (amended) | 2026-12-22 |
| 0129 | [The 503 for an unhealthy upstream sets Retry-After to the poll interval](0129-an-unhealthy-503-sets-retry-after-to-the-poll-interval.md) | Accepted | 2026-12-22 |
| 0131 | [The gate refuses to start on a checker_url that is not an absolute http URL](0131-the-gate-refuses-to-start-on-a-checker-url-that-is-not-absolute.md) | Accepted | 2026-12-24 |
| 0132 | [A health answer without targets is a failed poll](0132-a-health-answer-without-targets-is-a-failed-poll.md) | Accepted | 2026-12-24 |
| 0134 | [A returning health target logs its health again](0134-a-returning-health-target-logs-its-health-again.md) | Accepted | 2026-12-24 |
| 0135 | [The health poller keeps HTTP/2 without pings](0135-the-health-poller-keeps-http-2-without-pings.md) | Superseded | 2026-12-24 |
| 0136 | [Each health poll opens its own connection](0136-each-health-poll-opens-its-own-connection.md) | Accepted | 2026-12-24 |
| 0137 | [The health poller uses HTTP/1.1 only](0137-the-health-poller-uses-http-1-1-only.md) | Accepted | 2026-12-24 |
| 0139 | [The health answer names each target's state](0139-the-health-answer-names-each-targets-state.md) | Accepted | 2026-12-24 |
| 0140 | [The gate logs when a route's health becomes unknown](0140-the-gate-logs-when-a-routes-health-becomes-unknown.md) | Accepted | 2026-12-24 |
| 0142 | [The gate refuses duplicate and empty route names](0142-the-gate-refuses-duplicate-and-empty-route-names.md) | Accepted | 2026-12-26 |
| 0143 | [A zero duration in the gate config is written `0s`](0143-a-zero-duration-in-the-gate-config-is-written-0s.md) | Accepted | 2026-12-26 |
| 0146 | [The gate passes flushes through and refuses upgrades](0146-the-gate-passes-flushes-through-and-refuses-upgrades.md) | Accepted (amended) | 2026-12-27 |
| 0182 | [The checker and the gate keep different time zones in the demo](0182-the-checker-and-the-gate-keep-different-time-zones-in-the-demo.md) | Accepted | 2026-12-28 |
| 0195 | [The gate serves its status on a second port without a login](0195-the-gate-serves-its-status-on-a-second-port-without-a-login.md) | Accepted | 2026-12-29 |
| 0196 | [The gate refuses to start when it can't open its status port](0196-the-gate-refuses-to-start-when-it-cant-open-its-status-port.md) | Accepted | 2026-12-29 |
| 0198 | [The Gate page tells a gate without a checker from one that lost it](0198-the-gate-page-tells-a-gate-without-a-checker-from-one-that-lost-it.md) | Accepted | 2026-12-29 |
| 0199 | [The Gate page says when the checker has no target for a route](0199-the-gate-page-says-when-the-checker-has-no-target-for-a-route.md) | Accepted | 2026-12-29 |
| 0202 | [The Gate page shows the settings a route really uses](0202-the-gate-page-shows-the-settings-a-route-really-uses.md) | Accepted | 2026-12-29 |
| 0207 | [The gate works out each route's Request Handling](0207-the-gate-works-out-each-routes-request-handling.md) | Accepted | 2026-12-29 |
| 0208 | [The gate answers its status at GET /routes](0208-the-gate-answers-its-status-at-get-routes.md) | Accepted (amended) | 2026-12-29 |
| 0216 | [The gate and the checker write no passwords to their logs](0216-the-gate-and-the-checker-write-no-passwords-to-their-logs.md) | Accepted (amended) | 2026-12-29 |
| 0229 | [A server block without a port stops the start of the gate and the tailer](0229-a-server-block-without-a-port-stops-the-start-of-the-gate-and-the-tailer.md) | Accepted | 2026-12-29 |
| 0230 | [No password from any URL in the config reaches the logs](0230-no-password-from-any-url-in-the-config-reaches-the-logs.md) | Accepted (amended) | 2026-12-29 |
| 0235 | [Text that looks like a password is hidden in a URL](0235-text-that-looks-like-a-password-is-hidden-in-a-url.md) | Accepted | 2026-12-29 |
| 0236 | [A port that isn't a number is hidden](0236-a-port-that-isnt-a-number-is-hidden.md) | Accepted | 2026-12-29 |
| 0242 | [The gate refuses the same port number for clients and status](0242-the-gate-refuses-the-same-port-number-for-clients-and-status.md) | Accepted | 2026-12-29 |
| 0253 | [The gate forwards an upgrade request without the upgrade](0253-the-gate-forwards-an-upgrade-request-without-the-upgrade.md) | Accepted | 2026-12-30 |
| 0259 | [The gate refuses to start with `enable_ssl: true`](0259-the-gate-refuses-to-start-with-enable-ssl.md) | Accepted | 2026-12-30 |
| 0260 | [A route prefix starts with a slash](0260-a-route-prefix-starts-with-a-slash.md) | Accepted | 2026-12-30 |
| 0273 | [The gate refuses control characters in route prefixes](0273-the-gate-refuses-control-characters-in-route-prefixes.md) | Accepted | 2026-12-30 |
| 0274 | [A route prefix is written as the decoded path](0274-a-route-prefix-is-written-as-the-decoded-path.md) | Accepted | 2026-12-30 |
| 0280 | [The gate logs one line when it is up](0280-the-gate-logs-one-line-when-it-is-up.md) | Accepted | 2026-12-30 |
| 0292 | [A request for exactly the prefix reaches the location as written](0292-a-request-for-exactly-the-prefix-reaches-the-location-as-written.md) | Accepted | 2026-12-30 |
| 0293 | [Every answer of the gate carries its request ID](0293-every-answer-of-the-gate-carries-its-request-id.md) | Accepted | 2026-12-30 |
| 0297 | [The request ID is made with `uuid.NewV7()`](0297-the-request-id-is-made-with-uuid-newv7.md) | Accepted | 2026-12-30 |
| 0303 | [A route has one location or a list of named instances](0303-a-route-has-one-location-or-a-list-of-named-instances.md) | Accepted | 2027-01-02 |
| 0304 | [Each upstream instance has its own breaker](0304-each-upstream-instance-has-its-own-breaker.md) | Accepted (amended) | 2027-01-02 |
| 0305 | [A retry goes to another instance at once](0305-a-retry-goes-to-another-instance-at-once.md) | Accepted | 2027-01-02 |
| 0306 | [A route without a usable instance answers 503 at once](0306-a-route-without-a-usable-instance-answers-503-at-once.md) | Accepted | 2027-01-02 |
| 0309 | [The gate's status lists the instances of every route](0309-the-gates-status-lists-the-instances-of-every-route.md) | Accepted | 2027-01-02 |
| 0310 | [One request counts at most once for an instance's breaker](0310-one-request-counts-at-most-once-for-an-instances-breaker.md) | Accepted | 2027-01-02 |

## limiter

The Redis token-bucket rate limiter.

| No. | Decision | Status | Date |
| --- | --- | --- | --- |
| 0039 | [Token bucket with whole-interval refill](0039-token-bucket-with-whole-interval-refill.md) | Accepted | 2026-10-27 |
| 0040 | [Limiter state lives only in Redis](0040-limiter-state-lives-only-in-redis.md) | Accepted | 2026-10-30 |
| 0041 | [`WATCH`/`MULTI`/`EXEC` from Go instead of a Lua script](0041-watch-multi-exec-from-go-instead-of-a-lua-script.md) | Accepted | 2026-10-30 |
| 0042 | [One hash per caller, no expiry for now](0042-one-hash-per-caller-no-expiry-for-now.md) | Superseded | 2026-10-31 |
| 0043 | [`limit` takes a `ctx`, and `Limiter` is exported](0043-limit-takes-a-ctx-and-limiter-is-exported.md) | Accepted | 2026-10-31 |
| 0044 | [Limiter tests run against miniredis with the caller's `now`](0044-limiter-tests-run-against-miniredis-with-the-caller-s-now.md) | Accepted | 2026-10-31 |
| 0045 | [`main` owns the Redis client](0045-main-owns-the-redis-client.md) | Accepted | 2026-10-31 |
| 0046 | [The caller key is the IP without the port](0046-the-caller-key-is-the-ip-without-the-port-and-the-limiter.md) | Accepted (amended) | 2026-10-31 |
| 0047 | [The retry loop gives up only on a transaction conflict](0047-the-retry-loop-gives-up-only-on-a-transaction-conflict.md) | Accepted | 2026-10-31 |
| 0078 | [The limiter runs innermost in the chain](0078-the-limiter-runs-innermost-in-the-chain.md) | Accepted | 2026-10-31 |
| 0048 | [The limiter reads the clock from Redis](0048-the-limiter-reads-the-clock-from-redis.md) | Accepted | 2026-11-01 |
| 0049 | [Idle callers expire after a full refill](0049-idle-callers-expire-after-a-full-refill.md) | Accepted | 2026-11-01 |
| 0050 | [No `Retry-After` header on 429](0050-no-retry-after-header-on-429.md) | Accepted | 2026-11-01 |
| 0051 | [The caller key is the canonical, unmapped IP](0051-the-caller-key-is-the-canonical-unmapped-ip.md) | Accepted | 2026-11-02 |
| 0052 | [The limiter fails open, bounded by 100 ms](0052-the-limiter-fails-open-bounded-by-100-ms.md) | Accepted | 2026-11-02 |
| 0200 | [The Gate page shows the rate limit's rule but no callers](0200-the-gate-page-shows-the-rate-limits-rule-but-no-callers.md) | Accepted | 2026-12-29 |
| 0201 | [The Gate page has no warning for a lost Redis or issuer](0201-the-gate-page-has-no-warning-for-a-lost-redis-or-issuer.md) | Accepted | 2026-12-29 |

## auth

API keys, tokens and how the gateway verifies callers.

| No. | Decision | Status | Date |
| --- | --- | --- | --- |
| 0059 | [API keys, stored as a hashed Redis string per key](0059-api-keys-stored-as-a-hashed-redis-string-per-key.md) | Accepted (amended) | 2026-11-22 |
| 0060 | [The auth lookup fails closed and is bounded by client timeouts](0060-the-auth-lookup-fails-closed-and-is-bounded-by-client.md) | Accepted | 2026-11-22 |
| 0061 | [The identity goes upstream as `X-Client-Id` and the key never does](0061-the-identity-goes-upstream-as-x-client-id-and-the-key-never.md) | Accepted | 2026-11-22 |
| 0062 | [Clients exchange their API key for a short-lived signed token at a separate issuer program](0062-clients-exchange-their-api-key-for-a-short-lived-signed.md) | Accepted | 2026-11-23 |
| 0079 | [The API key command is renamed `apikey`](0079-the-api-key-command-is-renamed-apikey.md) | Accepted | 2026-11-23 |
| 0070 | [Delay 60 minutes, gate refresh 5 minutes, both in minutes and configurable](0070-delay-60-minutes-gate-refresh-5-minutes-both-in-minutes-and.md) | Accepted | 2026-11-25 |
| 0073 | [The gate uses `keyfunc` for the key set](0073-the-gate-uses-keyfunc-for-the-key-set.md) | Accepted | 2026-11-25 |
| 0074 | [The gate refuses to start when the first key set fetch fails](0074-the-gate-refuses-to-start-when-the-first-key-set-fetch-fails.md) | Accepted | 2026-11-25 |
| 0075 | [The gate accepts tokens only, with no Redis lookup](0075-the-gate-accepts-tokens-only-with-no-redis-lookup.md) | Accepted | 2026-11-25 |
| 0076 | [The proxy strips `Authorization`](0076-the-proxy-strips-authorization-and-the-issuer-url-is-a-base.md) | Accepted | 2026-11-25 |
| 0077 | [The compose demo proves the refresh pickup and the shutdown](0077-the-compose-demo-proves-the-refresh-pickup-and-the-shutdown.md) | Accepted | 2026-11-25 |
| 0083 | [`issuer_url` is a base URL](0083-issuer-url-is-a-base-url.md) | Accepted | 2026-11-25 |
| 0201 | [The Gate page has no warning for a lost Redis or issuer](0201-the-gate-page-has-no-warning-for-a-lost-redis-or-issuer.md) | Accepted | 2026-12-29 |

## issuer

The token issuer: signing keys, rotation and endpoints.

| No. | Decision | Status | Date |
| --- | --- | --- | --- |
| 0063 | [One `issuer` binary with `serve` and `keygen`](0063-one-issuer-binary-with-serve-and-keygen-and-the-old-key.md) | Accepted | 2026-11-23 |
| 0065 | [Signing keys are one ES256 PKCS#8 PEM file per key, named by their kid](0065-signing-keys-are-one-es256-pkcs-8-pem-file-per-key-named-by.md) | Accepted | 2026-11-24 |
| 0066 | [`serve` creates the keys directory and the first key when none exists](0066-serve-creates-the-keys-directory-and-the-first-key-when.md) | Accepted | 2026-11-24 |
| 0067 | [Keys are loaded in `runServe` and passed in](0067-keys-are-loaded-in-runserve-and-passed-in-and-a-library.md) | Accepted | 2026-11-24 |
| 0068 | [A 10 minute token](0068-a-10-minute-token-a-missing-api-key-is-401-and-the-signing.md) | Accepted | 2026-11-24 |
| 0080 | [A library signs the tokens](0080-a-library-signs-the-tokens.md) | Accepted | 2026-11-24 |
| 0081 | [A missing API key gets 401](0081-a-missing-api-key-gets-401.md) | Accepted | 2026-11-24 |
| 0082 | [The signing key is a placeholder until ENG-80](0082-the-signing-key-is-a-placeholder-until-eng-80.md) | Superseded | 2026-11-24 |
| 0069 | [A new key is published first and signs later, and the issuer decides on its own](0069-a-new-key-is-published-first-and-signs-later-and-the-issuer.md) | Accepted | 2026-11-25 |
| 0070 | [Delay 60 minutes, gate refresh 5 minutes, both in minutes and configurable](0070-delay-60-minutes-gate-refresh-5-minutes-both-in-minutes-and.md) | Accepted | 2026-11-25 |
| 0071 | [A superseded key is removed after the signer's takeover plus the token lifetime plus a margin](0071-a-superseded-key-is-removed-after-the-signer-s-takeover.md) | Accepted | 2026-11-25 |
| 0072 | [The JWK type is the issuer's own, and the handler owns its keys](0072-the-jwk-type-is-the-issuer-s-own-and-the-handler-owns-its.md) | Accepted | 2026-11-25 |
| 0254 | [The issuer writes its log to `LOG_FILE`](0254-the-issuer-writes-its-log-to-log-file.md) | Accepted | 2026-12-30 |
| 0255 | [The issuer refuses to start with `enable_ssl: true`](0255-the-issuer-refuses-to-start-with-enable-ssl.md) | Accepted | 2026-12-30 |

## checker

The health checker: workers, scheduling, results and output.

| No. | Decision | Status | Date |
| --- | --- | --- | --- |
| 0018 | [`Target` is a type alias for `config.TargetConfig`](0018-target-is-a-type-alias-for-config-targetconfig.md) | Accepted | 2026-10-20 |
| 0019 | [One `Checker` with `Workers` goroutines on one shared target channel](0019-one-checker-with-workers-goroutines-on-one-shared-target.md) | Accepted | 2026-10-21 |
| 0020 | [An `Outcome` enum on `Result`, decided inside the worker](0020-an-outcome-enum-on-result-decided-inside-the-worker.md) | Accepted | 2026-10-22 |
| 0021 | [Classify network errors with `net`, not `syscall`](0021-classify-network-errors-with-net-not-syscall.md) | Accepted | 2026-10-22 |
| 0022 | [A worker's send on `results` is a `select` case](0022-a-worker-s-send-on-results-is-a-select-case.md) | Accepted | 2026-10-22 |
| 0024 | [The round table prints to stdout, not through slog](0024-the-round-table-prints-to-stdout-not-through-slog.md) | Accepted | 2026-10-22 |
| 0025 | [The round table redraws in place on a terminal only](0025-the-round-table-redraws-in-place-on-a-terminal-only.md) | Accepted (amended) | 2026-10-22 |
| 0026 | [Local time in the container via embedded tzdata](0026-local-time-in-the-container-via-embedded-tzdata.md) | Accepted | 2026-10-22 |
| 0027 | [Colour is applied to whole lines after the tabwriter flush](0027-colour-is-applied-to-whole-lines-after-the-tabwriter-flush.md) | Accepted | 2026-10-22 |
| 0028 | [The compose demo is a small stress test](0028-the-compose-demo-is-a-small-stress-test.md) | Accepted (amended) | 2026-10-22 |
| 0029 | [The compose checker targets the services directly](0029-the-compose-checker-targets-the-services-directly.md) | Accepted | 2026-10-22 |
| 0030 | [The scheduler tracks which targets are in flight, not whether a round is running](0030-the-scheduler-tracks-which-targets-are-in-flight-not.md) | Accepted | 2026-10-23 |
| 0031 | [The scheduler is the only owner of `busy`; the gatherer reports finished names on `c.busy`](0031-the-scheduler-is-the-only-owner-of-busy-the-gatherer.md) | Accepted | 2026-10-23 |
| 0032 | [Every channel send in the checker sits in a `select` with `ctx.Done()`](0032-every-channel-send-in-the-checker-sits-in-a-select-with-ctx.md) | Accepted | 2026-10-23 |
| 0033 | [The gatherer prints on a ticker and shows the latest result per target](0033-the-gatherer-prints-on-a-ticker-and-shows-the-latest-result.md) | Accepted | 2026-10-24 |
| 0034 | [The compose demo timeout is 10 s](0034-the-compose-demo-timeout-is-10-s.md) | Accepted | 2026-10-24 |
| 0035 | [`OutcomeUnknownError` is the zero value of `Outcome`](0035-outcomeunknownerror-is-the-zero-value-of-outcome.md) | Accepted | 2026-10-26 |
| 0036 | [`NewChecker` returns errors for bad config, with no defaults](0036-newchecker-returns-errors-for-bad-config-with-no-defaults.md) | Accepted | 2026-10-26 |
| 0037 | [Channels are closed in `Schedule`, in a fixed order](0037-channels-are-closed-in-schedule-in-a-fixed-order.md) | Accepted | 2026-10-26 |
| 0038 | [Checker tests use `httptest` and count server hits](0038-checker-tests-use-httptest-and-count-server-hits.md) | Accepted | 2026-10-26 |
| 0122 | [The gate polls the checker for upstream health over HTTP](0122-the-gate-polls-the-checker-for-health-over-http.md) | Accepted | 2026-12-22 |
| 0126 | [A target is unhealthy after a set number of failed probes in a row, 2 by default](0126-a-target-is-unhealthy-after-two-failed-probes-in-a-row.md) | Accepted | 2026-12-22 |
| 0128 | [A checker that feeds a gate probes the services directly](0128-a-checker-that-feeds-a-gate-probes-the-services-directly.md) | Accepted | 2026-12-22 |
| 0130 | [The checker's health endpoint has no auth and stays on the internal network](0130-the-checker-health-endpoint-has-no-auth.md) | Accepted | 2026-12-22 |
| 0133 | [The health endpoint answers 503 when probe results stop](0133-the-health-endpoint-answers-503-when-probe-results-stop.md) | Accepted | 2026-12-24 |
| 0138 | [A target's health is unknown until its probes settle it](0138-a-targets-health-is-unknown-until-probes-settle-it.md) | Accepted | 2026-12-24 |
| 0139 | [The health answer names each target's state](0139-the-health-answer-names-each-targets-state.md) | Accepted | 2026-12-24 |
| 0145 | [Each target probe opens its own connection](0145-each-target-probe-opens-its-own-connection.md) | Accepted | 2026-12-27 |
| 0147 | [The last table goes below the earlier one](0147-the-last-table-goes-below-the-earlier-one.md) | Accepted | 2026-12-27 |
| 0148 | [Target probes use HTTP/1.1 only](0148-target-probes-use-http-1-1-only.md) | Accepted | 2026-12-27 |
| 0151 | [The checker serves the latest probe results on their own endpoint](0151-the-checker-serves-the-latest-probe-results-on-their-own-endpoint.md) | Accepted (amended) | 2026-12-27 |
| 0152 | [The targets answer has result names and no error texts](0152-the-targets-answer-has-result-names-and-no-error-texts.md) | Accepted | 2026-12-27 |
| 0153 | [The targets answer keeps old results and marks them stale](0153-the-targets-answer-keeps-old-results-and-marks-them-stale.md) | Accepted | 2026-12-27 |
| 0162 | [The targets answer counts failed probes in a row](0162-the-targets-answer-counts-failed-probes-in-a-row.md) | Accepted | 2026-12-28 |
| 0163 | [The targets answer gives probe times and the checker's current time](0163-the-targets-answer-gives-probe-times-and-the-checkers-current-time.md) | Accepted | 2026-12-28 |
| 0175 | [The targets answer extends the shape of the health answer](0175-the-targets-answer-extends-the-shape-of-the-health-answer.md) | Accepted | 2026-12-28 |
| 0182 | [The checker and the gate keep different time zones in the demo](0182-the-checker-and-the-gate-keep-different-time-zones-in-the-demo.md) | Accepted | 2026-12-28 |
| 0187 | [The checker refuses a target without a name](0187-the-checker-refuses-a-target-without-a-name.md) | Accepted | 2026-12-29 |
| 0216 | [The gate and the checker write no passwords to their logs](0216-the-gate-and-the-checker-write-no-passwords-to-their-logs.md) | Accepted (amended) | 2026-12-29 |
| 0230 | [No password from any URL in the config reaches the logs](0230-no-password-from-any-url-in-the-config-reaches-the-logs.md) | Accepted (amended) | 2026-12-29 |
| 0235 | [Text that looks like a password is hidden in a URL](0235-text-that-looks-like-a-password-is-hidden-in-a-url.md) | Accepted | 2026-12-29 |
| 0236 | [A port that isn't a number is hidden](0236-a-port-that-isnt-a-number-is-hidden.md) | Accepted | 2026-12-29 |
| 0252 | [The checker waits two seconds for its last table](0252-the-checker-waits-two-seconds-for-its-last-table.md) | Accepted | 2026-12-30 |
| 0258 | [The checker refuses control characters in target names](0258-the-checker-refuses-control-characters-in-target-names.md) | Accepted | 2026-12-30 |
| 0261 | [A target's uptime is the share of time it was healthy](0261-a-targets-uptime-is-the-share-of-time-it-was-healthy.md) | Accepted | 2026-12-30 |
| 0262 | [An outage starts when the target becomes unhealthy](0262-an-outage-starts-when-the-target-becomes-unhealthy.md) | Accepted | 2026-12-30 |
| 0263 | [Time in which a target wasn't watched is no data](0263-time-in-which-a-target-wasnt-watched-is-no-data.md) | Accepted (amended) | 2026-12-30 |
| 0264 | [The checker keeps its history in a SQLite file](0264-the-checker-keeps-its-history-in-a-sqlite-file.md) | Accepted | 2026-12-30 |
| 0265 | [The checker always records its history](0265-the-checker-always-records-its-history.md) | Accepted | 2026-12-30 |
| 0266 | [The checker keeps probing when its history can't be stored](0266-the-checker-keeps-probing-when-its-history-cant-be-stored.md) | Accepted | 2026-12-30 |
| 0267 | [History is kept for 90 days unless a setting says otherwise](0267-history-is-kept-for-90-days-unless-a-setting-says-otherwise.md) | Accepted (amended) | 2026-12-30 |
| 0268 | [History belongs to a target's name](0268-history-belongs-to-a-targets-name.md) | Accepted | 2026-12-30 |
| 0269 | [The dashboard shows a target's last 24 hours and last 90 days](0269-the-dashboard-shows-a-targets-last-24-hours-and-last-90-days.md) | Superseded | 2026-12-30 |
| 0270 | [The days of the history are UTC days](0270-the-days-of-the-history-are-utc-days.md) | Accepted (amended) | 2026-12-30 |
| 0271 | [The first version of the history has no list of outages](0271-the-first-version-of-the-history-has-no-list-of-outages.md) | Superseded | 2026-12-30 |
| 0272 | [The checker refuses target names that aren't valid UTF-8](0272-the-checker-refuses-target-names-that-arent-valid-utf-8.md) | Accepted | 2026-12-30 |
| 0275 | [The history settings are `history.path` and `history.retention_days`](0275-the-history-settings-are-history-path-and-history-retention-days.md) | Accepted | 2026-12-30 |
| 0276 | [The checker refuses to start with a negative retention time](0276-the-checker-refuses-to-start-with-a-negative-retention-time.md) | Accepted | 2026-12-30 |
| 0277 | [The checker saves the time of the latest results every ten seconds](0277-the-checker-saves-the-time-of-the-latest-results-every-ten-seconds.md) | Accepted (amended) | 2026-12-30 |
| 0281 | [The History view zooms from 90 days to single probes](0281-the-history-view-zooms-from-90-days-to-single-probes.md) | Accepted | 2026-12-30 |
| 0282 | [The History view lists outages with their result, grouped into incidents](0282-the-history-view-lists-outages-with-their-result-grouped-into-incidents.md) | Accepted | 2026-12-30 |
| 0283 | [Single probes are kept for 24 hours, and longer around a change of health](0283-single-probes-are-kept-for-24-hours-and-longer-around-a-change-of-health.md) | Accepted (amended) | 2026-12-30 |
| 0284 | [The history tells a checker that wasn't running from missing data](0284-the-history-tells-a-checker-that-wasnt-running-from-missing-data.md) | Accepted (amended) | 2026-12-30 |
| 0285 | [The page works out uptime, bars and incidents](0285-the-page-works-out-uptime-bars-and-incidents.md) | Accepted | 2026-12-30 |
| 0286 | [The history answer has daily totals and at most 1,000 outages per target](0286-the-history-answer-has-daily-totals-and-at-most-1-000-outages-per-target.md) | Accepted (amended) | 2026-12-30 |
| 0291 | [The history has two JSON answers, one for all targets and one for single probes](0291-the-history-has-two-json-answers.md) | Accepted (amended) | 2026-12-30 |
| 0294 | [A clock that is set back a little makes the history wait](0294-a-clock-that-is-set-back-a-little-makes-the-history-wait.md) | Accepted | 2026-12-30 |
| 0295 | [The history answer says from when on history is kept](0295-the-history-answer-says-from-when-on-history-is-kept.md) | Accepted | 2026-12-30 |
| 0296 | [The history answer has at most 1,000 times without data per target](0296-the-history-answer-has-at-most-1-000-times-without-data-per-target.md) | Accepted | 2026-12-30 |
| 0298 | [Old history is deleted only after an hour of undisturbed running](0298-old-history-is-deleted-only-after-an-hour-of-undisturbed-running.md) | Accepted (amended) | 2027-01-01 |
| 0299 | [On a full disk, stored target probes make room for health](0299-on-a-full-disk-stored-target-probes-make-room-for-health.md) | Accepted | 2027-01-01 |
| 0300 | [The first known health counts as a change when target probes are kept](0300-the-first-known-health-counts-as-a-change-when-target-probes-are-kept.md) | Accepted | 2027-01-01 |
| 0301 | [The end of a period of target probes isn't part of it](0301-the-end-of-a-period-of-target-probes-isnt-part-of-it.md) | Accepted | 2027-01-01 |

## tailer

The log tailer.

| No. | Decision | Status | Date |
| --- | --- | --- | --- |
| 0056 | [The tailer detects a rotation at EOF by comparing the handle with the path](0056-the-tailer-detects-a-rotation-at-eof-by-comparing-the.md) | Accepted | 2026-11-19 |
| 0057 | [One line channel and one printer, with `StreamAll` owning the shutdown order](0057-one-line-channel-and-one-printer-with-streamall-owning-the.md) | Accepted | 2026-11-19 |
| 0058 | [The send in `Stream` is a `select` with `ctx.Done()`, and there is no timeout on `printer.Wait()`](0058-the-send-in-stream-is-a-select-with-ctx-done-and-there-is.md) | Accepted | 2026-11-19 |
| 0210 | [The tailer streams its lines to the page as server-sent events](0210-the-tailer-streams-its-lines-to-the-page-as-server-sent-events.md) | Accepted | 2026-12-29 |
| 0211 | [The tailer keeps its latest 2,000 lines and sends them first](0211-the-tailer-keeps-its-latest-2-000-lines-and-sends-them-first.md) | Accepted (amended) | 2026-12-29 |
| 0212 | [A page that reconnects gets the lines it missed](0212-a-page-that-reconnects-gets-the-lines-it-missed.md) | Accepted | 2026-12-29 |
| 0213 | [A slow page skips lines and says so](0213-a-slow-page-skips-lines-and-says-so.md) | Accepted | 2026-12-29 |
| 0214 | [A blocked output also holds back the Tailer page](0214-a-blocked-output-also-holds-back-the-tailer-page.md) | Accepted | 2026-12-29 |
| 0215 | [The tailer serves log lines without a login on an unpublished port](0215-the-tailer-serves-log-lines-without-a-login-on-an-unpublished-port.md) | Accepted | 2026-12-29 |
| 0217 | [The tailer refuses to start when it can't open its port](0217-the-tailer-refuses-to-start-when-it-cant-open-its-port.md) | Accepted | 2026-12-29 |
| 0218 | [The tailer sends a sign of life every two seconds](0218-the-tailer-sends-a-sign-of-life-every-two-seconds.md) | Accepted | 2026-12-29 |
| 0221 | [The tailer sends a line's source and text, and the page parses it](0221-the-tailer-sends-a-lines-source-and-text-and-the-page-parses-it.md) | Accepted | 2026-12-29 |
| 0229 | [A server block without a port stops the start of the gate and the tailer](0229-a-server-block-without-a-port-stops-the-start-of-the-gate-and-the-tailer.md) | Accepted | 2026-12-29 |
| 0245 | [The tailer ends a connection that takes nothing for ten minutes](0245-the-tailer-ends-a-connection-that-takes-nothing-for-ten-minutes.md) | Accepted | 2026-12-29 |

## dashboard

The web app that shows what the checker, the gate and the tailer know.

| No. | Decision | Status | Date |
| --- | --- | --- | --- |
| 0149 | [The dashboard is a separate web app in its own directory](0149-the-dashboard-is-a-separate-web-app-in-its-own-directory.md) | Accepted | 2026-12-27 |
| 0150 | [The dashboard shows each target's health and latest probe result](0150-the-dashboard-shows-each-targets-health-and-latest-probe-result.md) | Accepted (amended) | 2026-12-27 |
| 0151 | [The checker serves the latest probe results on their own endpoint](0151-the-checker-serves-the-latest-probe-results-on-their-own-endpoint.md) | Accepted (amended) | 2026-12-27 |
| 0152 | [The targets answer has result names and no error texts](0152-the-targets-answer-has-result-names-and-no-error-texts.md) | Accepted | 2026-12-27 |
| 0153 | [The targets answer keeps old results and marks them stale](0153-the-targets-answer-keeps-old-results-and-marks-them-stale.md) | Accepted | 2026-12-27 |
| 0154 | [The dashboard has its own Node server in front of the checker](0154-the-dashboard-has-its-own-node-server-in-front-of-the-checker.md) | Accepted (amended) | 2026-12-27 |
| 0155 | [The dashboard is built with Vite, React and Hono](0155-the-dashboard-is-built-with-vite-react-and-hono.md) | Accepted | 2026-12-27 |
| 0156 | [The dashboard is styled with Tailwind CSS and shadcn/ui](0156-the-dashboard-is-styled-with-tailwind-and-shadcn-ui.md) | Accepted | 2026-12-27 |
| 0157 | [The dashboard is published on localhost without a login](0157-the-dashboard-is-published-on-localhost-without-a-login.md) | Accepted | 2026-12-27 |
| 0158 | [The dashboard has its own CI job](0158-the-dashboard-has-its-own-ci-job.md) | Accepted (amended) | 2026-12-27 |
| 0161 | [The dashboard uses the panel layout](0161-the-dashboard-uses-the-panel-layout.md) | Accepted | 2026-12-28 |
| 0162 | [The targets answer counts failed probes in a row](0162-the-targets-answer-counts-failed-probes-in-a-row.md) | Accepted | 2026-12-28 |
| 0163 | [The targets answer gives probe times and the checker's current time](0163-the-targets-answer-gives-probe-times-and-the-checkers-current-time.md) | Accepted | 2026-12-28 |
| 0164 | [The dashboard says "Failed in a row" and shows the real count](0164-the-dashboard-says-failed-in-a-row-and-shows-the-real-count.md) | Accepted | 2026-12-28 |
| 0165 | [The dashboard has status squares and health filters, but no search or sorting](0165-the-dashboard-has-status-squares-and-health-filters-but-no-search-or-sorting.md) | Accepted (amended) | 2026-12-28 |
| 0166 | [The dashboard has no table view](0166-the-dashboard-has-no-table-view.md) | Accepted | 2026-12-28 |
| 0167 | [The dashboard follows the system's light or dark theme](0167-the-dashboard-follows-the-systems-light-or-dark-theme.md) | Superseded | 2026-12-28 |
| 0168 | [The first version of the dashboard is for desktop only](0168-the-first-version-of-the-dashboard-is-for-desktop-only.md) | Accepted (amended) | 2026-12-28 |
| 0169 | [The navigation shows Gate and Tailer as disabled](0169-the-navigation-shows-gate-and-tailer-as-disabled.md) | Accepted (amended) | 2026-12-28 |
| 0170 | [The dashboard's CI job is required and runs on every pull request](0170-the-dashboards-ci-job-is-required-and-runs-on-every-pull-request.md) | Accepted | 2026-12-28 |
| 0171 | [The selected target stays selected until the user picks another](0171-the-selected-target-stays-selected-until-the-user-picks-another.md) | Accepted (amended) | 2026-12-28 |
| 0172 | [The dashboard asks at once when its tab is shown again](0172-the-dashboard-asks-at-once-when-its-tab-is-shown-again.md) | Accepted (amended) | 2026-12-28 |
| 0173 | [The dashboard says when no result has ever arrived](0173-the-dashboard-says-when-no-result-has-ever-arrived.md) | Accepted | 2026-12-28 |
| 0174 | [The dashboard waits five seconds for an answer](0174-the-dashboard-waits-five-seconds-for-an-answer.md) | Accepted (amended) | 2026-12-28 |
| 0175 | [The targets answer extends the shape of the health answer](0175-the-targets-answer-extends-the-shape-of-the-health-answer.md) | Accepted | 2026-12-28 |
| 0176 | [The dashboard listens on localhost unless HOST says otherwise](0176-the-dashboard-listens-on-localhost-unless-host-says-otherwise.md) | Accepted | 2026-12-28 |
| 0177 | [The header counts unknown targets when none is unhealthy](0177-the-header-counts-unknown-targets-when-none-is-unhealthy.md) | Accepted | 2026-12-28 |
| 0178 | [Disabled pages say "Soon"](0178-disabled-pages-say-soon.md) | Accepted (amended) | 2026-12-28 |
| 0179 | [The list sorts names the same way in every browser](0179-the-list-sorts-names-the-same-way-in-every-browser.md) | Accepted | 2026-12-28 |
| 0180 | [The banner says the date with the time results stopped](0180-the-banner-says-the-date-with-the-time-results-stopped.md) | Accepted | 2026-12-28 |
| 0181 | [Rows can look current for a moment after the computer sleeps](0181-rows-can-look-current-for-a-moment-after-the-computer-sleeps.md) | Accepted | 2026-12-28 |
| 0183 | [The "Show in Tailer" button says "Soon"](0183-the-show-in-tailer-button-says-soon.md) | Accepted (amended) | 2026-12-28 |
| 0184 | [A square with a dashed outline is a target that has not been probed yet](0184-a-square-with-a-dashed-outline-is-a-target-that-has-not-been-probed-yet.md) | Accepted | 2026-12-28 |
| 0185 | [The health filters keep their words when results are old](0185-the-health-filters-keep-their-words-when-results-are-old.md) | Accepted | 2026-12-28 |
| 0186 | [All squares have the same clear outline when results are old](0186-all-squares-have-the-same-clear-outline-when-results-are-old.md) | Accepted | 2026-12-28 |
| 0189 | [Each dashboard page has its own address](0189-each-dashboard-page-has-its-own-address.md) | Accepted | 2026-12-29 |
| 0190 | [A link to a dashboard page carries what to show in the address](0190-a-link-to-a-dashboard-page-carries-what-to-show-in-the-address.md) | Accepted (amended) | 2026-12-29 |
| 0191 | [The dashboard needs only the checker's address to start](0191-the-dashboard-needs-only-the-checkers-address-to-start.md) | Accepted | 2026-12-29 |
| 0192 | [Each page ends its own "Soon"](0192-each-page-ends-its-own-soon.md) | Accepted (amended) | 2026-12-29 |
| 0193 | [The Gate and Tailer pages are for desktop only](0193-the-gate-and-tailer-pages-are-for-desktop-only.md) | Accepted | 2026-12-29 |
| 0194 | [A page asks for data only while it is open, and remembers its place](0194-a-page-asks-for-data-only-while-it-is-open-and-remembers-its-place.md) | Accepted (amended) | 2026-12-29 |
| 0195 | [The gate serves its status on a second port without a login](0195-the-gate-serves-its-status-on-a-second-port-without-a-login.md) | Accepted | 2026-12-29 |
| 0197 | [The Gate page says "Testing" for every half-open breaker](0197-the-gate-page-says-testing-for-every-half-open-breaker.md) | Accepted | 2026-12-29 |
| 0198 | [The Gate page tells a gate without a checker from one that lost it](0198-the-gate-page-tells-a-gate-without-a-checker-from-one-that-lost-it.md) | Accepted | 2026-12-29 |
| 0199 | [The Gate page says when the checker has no target for a route](0199-the-gate-page-says-when-the-checker-has-no-target-for-a-route.md) | Accepted | 2026-12-29 |
| 0200 | [The Gate page shows the rate limit's rule but no callers](0200-the-gate-page-shows-the-rate-limits-rule-but-no-callers.md) | Accepted | 2026-12-29 |
| 0201 | [The Gate page has no warning for a lost Redis or issuer](0201-the-gate-page-has-no-warning-for-a-lost-redis-or-issuer.md) | Accepted | 2026-12-29 |
| 0202 | [The Gate page shows the settings a route really uses](0202-the-gate-page-shows-the-settings-a-route-really-uses.md) | Accepted | 2026-12-29 |
| 0203 | [The Gate page has squares and filters, but no search and no divider](0203-the-gate-page-has-squares-and-filters-but-no-search-and-no-divider.md) | Accepted | 2026-12-29 |
| 0204 | [Routes move only between two groups](0204-routes-move-only-between-two-groups.md) | Accepted (amended) | 2026-12-29 |
| 0205 | [The Gate page draws the request path in five steps](0205-the-gate-page-draws-the-request-path-in-five-steps.md) | Accepted | 2026-12-29 |
| 0206 | [The Gate page's header is about turned away requests only](0206-the-gate-pages-header-is-about-turned-away-requests-only.md) | Accepted | 2026-12-29 |
| 0207 | [The gate works out each route's Request Handling](0207-the-gate-works-out-each-routes-request-handling.md) | Accepted | 2026-12-29 |
| 0208 | [The gate answers its status at GET /routes](0208-the-gate-answers-its-status-at-get-routes.md) | Accepted (amended) | 2026-12-29 |
| 0209 | [The Gate page treats old data like the Checker page and drops the countdown](0209-the-gate-page-treats-old-data-like-the-checker-page-and-drops-the-countdown.md) | Accepted | 2026-12-29 |
| 0210 | [The tailer streams its lines to the page as server-sent events](0210-the-tailer-streams-its-lines-to-the-page-as-server-sent-events.md) | Accepted | 2026-12-29 |
| 0211 | [The tailer keeps its latest 2,000 lines and sends them first](0211-the-tailer-keeps-its-latest-2-000-lines-and-sends-them-first.md) | Accepted (amended) | 2026-12-29 |
| 0212 | [A page that reconnects gets the lines it missed](0212-a-page-that-reconnects-gets-the-lines-it-missed.md) | Accepted | 2026-12-29 |
| 0213 | [A slow page skips lines and says so](0213-a-slow-page-skips-lines-and-says-so.md) | Accepted | 2026-12-29 |
| 0214 | [A blocked output also holds back the Tailer page](0214-a-blocked-output-also-holds-back-the-tailer-page.md) | Accepted | 2026-12-29 |
| 0215 | [The tailer serves log lines without a login on an unpublished port](0215-the-tailer-serves-log-lines-without-a-login-on-an-unpublished-port.md) | Accepted | 2026-12-29 |
| 0218 | [The tailer sends a sign of life every two seconds](0218-the-tailer-sends-a-sign-of-life-every-two-seconds.md) | Accepted | 2026-12-29 |
| 0219 | [The Tailer page disconnects while it isn't shown and catches up later](0219-the-tailer-page-disconnects-while-it-isnt-shown-and-catches-up-later.md) | Accepted | 2026-12-29 |
| 0220 | [A row on the Tailer page shows the time that is in the line](0220-a-row-on-the-tailer-page-shows-the-time-that-is-in-the-line.md) | Accepted (amended) | 2026-12-29 |
| 0221 | [The tailer sends a line's source and text, and the page parses it](0221-the-tailer-sends-a-lines-source-and-text-and-the-page-parses-it.md) | Accepted | 2026-12-29 |
| 0222 | [The Tailer page gathers each round of the checker into one row](0222-the-tailer-page-gathers-each-round-of-the-checker-into-one-row.md) | Accepted | 2026-12-29 |
| 0223 | [The Tailer page doesn't fold bursts of equal lines](0223-the-tailer-page-doesnt-fold-bursts-of-equal-lines.md) | Accepted | 2026-12-29 |
| 0224 | [The Tailer page has filters, but no pause, no details and no clear](0224-the-tailer-page-has-filters-but-no-pause-no-details-and-no-clear.md) | Accepted | 2026-12-29 |
| 0225 | [Long lines on the Tailer page scroll sideways](0225-long-lines-on-the-tailer-page-scroll-sideways.md) | Accepted (amended) | 2026-12-29 |
| 0226 | [Nothing moves on the Tailer page while someone has scrolled up](0226-nothing-moves-on-the-tailer-page-while-someone-has-scrolled-up.md) | Accepted | 2026-12-29 |
| 0227 | [With a text filter, a round shows the target that matches](0227-with-a-text-filter-a-round-shows-the-target-that-matches.md) | Accepted | 2026-12-29 |
| 0228 | [Scrolling on the Tailer page is checked by hand](0228-scrolling-on-the-tailer-page-is-checked-by-hand.md) | Accepted | 2026-12-29 |
| 0231 | [The buttons between the pages come after both pages](0231-the-buttons-between-the-pages-come-after-both-pages.md) | Accepted | 2026-12-29 |
| 0232 | [A row on the Tailer page shows the date as well](0232-a-row-on-the-tailer-page-shows-the-date-as-well.md) | Accepted | 2026-12-29 |
| 0234 | [A name in the address doesn't change the health or handling filter](0234-a-name-in-the-address-doesnt-change-the-health-or-handling-filter.md) | Accepted | 2026-12-29 |
| 0237 | [An empty target in the address counts as no name](0237-an-empty-target-in-the-address-counts-as-no-name.md) | Accepted | 2026-12-29 |
| 0238 | [An empty route in the address counts as no name](0238-an-empty-route-in-the-address-counts-as-no-name.md) | Accepted | 2026-12-29 |
| 0239 | [The Tailer page's header says "Loading lines" and "No lines received"](0239-the-tailer-pages-header-says-loading-lines-and-no-lines-received.md) | Accepted | 2026-12-29 |
| 0240 | [A line the tailer cut says "Cut at 16 KB"](0240-a-line-the-tailer-cut-says-cut-at-16-kb.md) | Accepted | 2026-12-29 |
| 0241 | ["No target" and "not used" have their own shapes on the Gate page](0241-no-target-and-not-used-have-their-own-shapes-on-the-gate-page.md) | Accepted | 2026-12-29 |
| 0243 | [An old open breaker says "was open" and when it opened](0243-an-old-open-breaker-says-was-open-and-when-it-opened.md) | Accepted | 2026-12-29 |
| 0244 | [An open breaker whose time is over shows no time](0244-an-open-breaker-whose-time-is-over-shows-no-time.md) | Accepted | 2026-12-29 |
| 0246 | [The Gate page's countdown may go up when an answer arrives late](0246-the-gate-pages-countdown-may-go-up-when-an-answer-arrives-late.md) | Accepted | 2026-12-29 |
| 0247 | [A newer gap without a line in between replaces the older one](0247-a-newer-gap-without-a-line-in-between-replaces-the-older-one.md) | Accepted | 2026-12-29 |
| 0248 | [The row about missing lines drops off with the line below it](0248-the-row-about-missing-lines-drops-off-with-the-line-below-it.md) | Accepted | 2026-12-29 |
| 0249 | [The upstream step of a ready to test route says "next request"](0249-the-upstream-step-of-a-ready-to-test-route-says-next-request.md) | Accepted | 2026-12-30 |
| 0250 | [An open breaker shows when it opened only with old data](0250-an-open-breaker-shows-when-it-opened-only-with-old-data.md) | Accepted | 2026-12-30 |
| 0251 | [The request ID stays in its place in a line that can't be split](0251-the-request-id-stays-in-its-place-in-a-line-that-cant-be-split.md) | Accepted | 2026-12-30 |
| 0256 | [The dashboard has a theme switch](0256-the-dashboard-has-a-theme-switch.md) | Accepted | 2026-12-30 |
| 0257 | [The Gate page's squares work like the Checker page's](0257-the-gate-pages-squares-work-like-the-checker-pages.md) | Accepted | 2026-12-30 |
| 0261 | [A target's uptime is the share of time it was healthy](0261-a-targets-uptime-is-the-share-of-time-it-was-healthy.md) | Accepted | 2026-12-30 |
| 0263 | [Time in which a target wasn't watched is no data](0263-time-in-which-a-target-wasnt-watched-is-no-data.md) | Accepted (amended) | 2026-12-30 |
| 0266 | [The checker keeps probing when its history can't be stored](0266-the-checker-keeps-probing-when-its-history-cant-be-stored.md) | Accepted | 2026-12-30 |
| 0269 | [The dashboard shows a target's last 24 hours and last 90 days](0269-the-dashboard-shows-a-targets-last-24-hours-and-last-90-days.md) | Superseded | 2026-12-30 |
| 0270 | [The days of the history are UTC days](0270-the-days-of-the-history-are-utc-days.md) | Accepted (amended) | 2026-12-30 |
| 0271 | [The first version of the history has no list of outages](0271-the-first-version-of-the-history-has-no-list-of-outages.md) | Superseded | 2026-12-30 |
| 0278 | [The text filter doesn't search a round's column heading](0278-the-text-filter-doesnt-search-a-rounds-column-heading.md) | Accepted | 2026-12-30 |
| 0281 | [The History view zooms from 90 days to single probes](0281-the-history-view-zooms-from-90-days-to-single-probes.md) | Accepted | 2026-12-30 |
| 0282 | [The History view lists outages with their result, grouped into incidents](0282-the-history-view-lists-outages-with-their-result-grouped-into-incidents.md) | Accepted | 2026-12-30 |
| 0284 | [The history tells a checker that wasn't running from missing data](0284-the-history-tells-a-checker-that-wasnt-running-from-missing-data.md) | Accepted (amended) | 2026-12-30 |
| 0285 | [The page works out uptime, bars and incidents](0285-the-page-works-out-uptime-bars-and-incidents.md) | Accepted | 2026-12-30 |
| 0286 | [The history answer has daily totals and at most 1,000 outages per target](0286-the-history-answer-has-daily-totals-and-at-most-1-000-outages-per-target.md) | Accepted (amended) | 2026-12-30 |
| 0287 | [The History view reads the history on a change of health and every minute](0287-the-history-view-reads-the-history-on-a-change-of-health-and-every-minute.md) | Accepted (amended) | 2026-12-30 |
| 0288 | [The address says when the History view is open](0288-the-address-says-when-the-history-view-is-open.md) | Accepted | 2026-12-30 |
| 0289 | [The Checker page has a search for targets](0289-the-checker-page-has-a-search-for-targets.md) | Accepted | 2026-12-30 |
| 0290 | [All times in the History view are in UTC](0290-all-times-in-the-history-view-are-in-utc.md) | Accepted | 2026-12-30 |
| 0302 | [Switching between List and History is no step for the back button](0302-switching-between-list-and-history-is-no-step-for-the-back-button.md) | Accepted | 2027-01-02 |
| 0307 | [A route with an instance out needs attention](0307-a-route-with-an-instance-out-needs-attention.md) | Accepted | 2027-01-02 |
| 0308 | [The History view asks again when the targets arrive again](0308-the-history-view-asks-again-when-the-targets-arrive-again.md) | Accepted | 2027-01-02 |
| 0309 | [The gate's status lists the instances of every route](0309-the-gates-status-lists-the-instances-of-every-route.md) | Accepted | 2027-01-02 |
| 0291 | [The history has two JSON answers, one for all targets and one for single probes](0291-the-history-has-two-json-answers.md) | Accepted (amended) | 2026-12-30 |
| 0295 | [The history answer says from when on history is kept](0295-the-history-answer-says-from-when-on-history-is-kept.md) | Accepted | 2026-12-30 |
| 0296 | [The history answer has at most 1,000 times without data per target](0296-the-history-answer-has-at-most-1-000-times-without-data-per-target.md) | Accepted | 2026-12-30 |

## infra

Config loading, Docker, the compose demo and code shared by the programs.

| No. | Decision | Status | Date |
| --- | --- | --- | --- |
| 0001 | [One typed config struct per component](0001-one-typed-config-struct-per-component.md) | Accepted | 2026-09-20 |
| 0002 | [Generic loader `LoadYAML[T any](path) (*T, error)`](0002-generic-loader-loadyaml-t-any-path-t-error.md) | Accepted | 2026-09-20 |
| 0003 | [YAML via `github.com/goccy/go-yaml`](0003-yaml-via-github-com-goccy-go-yaml.md) | Accepted | 2026-09-20 |
| 0004 | [One `cmd/<name>/main.go` per program](0004-one-cmd-name-main-go-per-program.md) | Accepted | 2026-09-20 |
| 0007 | [No dummy backends in Go code](0007-no-dummy-backends-in-go-code.md) | Accepted | 2026-10-05 |
| 0023 | [One Dockerfile for all three programs](0023-one-dockerfile-for-all-three-programs.md) | Accepted | 2026-10-22 |
| 0026 | [Local time in the container via embedded tzdata](0026-local-time-in-the-container-via-embedded-tzdata.md) | Accepted | 2026-10-22 |
| 0028 | [The compose demo is a small stress test](0028-the-compose-demo-is-a-small-stress-test.md) | Accepted (amended) | 2026-10-22 |
| 0029 | [The compose checker targets the services directly](0029-the-compose-checker-targets-the-services-directly.md) | Accepted | 2026-10-22 |
| 0034 | [The compose demo timeout is 10 s](0034-the-compose-demo-timeout-is-10-s.md) | Accepted | 2026-10-24 |
| 0064 | [One shared `serve.Run` for both servers](0064-one-shared-serve-run-for-both-servers.md) | Accepted | 2026-11-23 |
| 0077 | [The compose demo proves the refresh pickup and the shutdown](0077-the-compose-demo-proves-the-refresh-pickup-and-the-shutdown.md) | Accepted | 2026-11-25 |
| 0104 | [CI runs gofmt, build, vet and race tests](0104-ci-runs-gofmt-build-vet-and-race-tests.md) | Accepted (amended) | 2026-12-19 |
| 0105 | [CI runs on pull requests and pushes to main](0105-ci-runs-on-pull-requests-and-pushes-to-main.md) | Accepted | 2026-12-19 |
| 0106 | [The CI check is required to merge into main](0106-the-ci-check-is-required-to-merge-into-main.md) | Accepted (amended) | 2026-12-19 |
| 0107 | [CI re-runs every test on every run](0107-ci-re-runs-every-test-on-every-run.md) | Accepted | 2026-12-20 |
| 0108 | [The CI job and its required check are named ci](0108-the-ci-job-and-its-required-check-are-named-ci.md) | Accepted | 2026-12-20 |
| 0109 | [CI checkout keeps no token, and actions stay on major tags](0109-ci-checkout-keeps-no-token-and-actions-stay-on-major-tags.md) | Accepted | 2026-12-20 |
| 0112 | [CI does not run when a pull request is edited](0112-ci-does-not-run-when-a-pull-request-is-edited.md) | Accepted | 2026-12-20 |
| 0130 | [The checker's health endpoint has no auth and stays on the internal network](0130-the-checker-health-endpoint-has-no-auth.md) | Accepted | 2026-12-22 |
| 0157 | [The dashboard is published on localhost without a login](0157-the-dashboard-is-published-on-localhost-without-a-login.md) | Accepted | 2026-12-27 |
| 0158 | [The dashboard has its own CI job](0158-the-dashboard-has-its-own-ci-job.md) | Accepted (amended) | 2026-12-27 |
| 0170 | [The dashboard's CI job is required and runs on every pull request](0170-the-dashboards-ci-job-is-required-and-runs-on-every-pull-request.md) | Accepted | 2026-12-28 |
| 0182 | [The checker and the gate keep different time zones in the demo](0182-the-checker-and-the-gate-keep-different-time-zones-in-the-demo.md) | Accepted | 2026-12-28 |
| 0188 | [Config errors give the line and the reason, not the text around them](0188-config-errors-give-the-line-and-the-reason-not-the-text-around-them.md) | Accepted (amended) | 2026-12-29 |
| 0215 | [The tailer serves log lines without a login on an unpublished port](0215-the-tailer-serves-log-lines-without-a-login-on-an-unpublished-port.md) | Accepted | 2026-12-29 |
| 0233 | [A config error never shows a URL's password](0233-a-config-error-never-shows-a-urls-password.md) | Accepted | 2026-12-29 |

## process

How the project is tracked and the code conventions.

| No. | Decision | Status | Date |
| --- | --- | --- | --- |
| 0053 | [Constant names follow Go style](0053-constant-names-follow-go-style.md) | Accepted | 2026-11-02 |
| 0054 | [Linear tracks the issues, with milestones per guide phase and labels per component](0054-linear-tracks-the-issues-with-milestones-per-guide-phase.md) | Accepted (amended) | 2026-11-14 |
| 0055 | [The Jira board is a one-off copy](0055-the-jira-board-is-a-one-off-copy.md) | Accepted | 2026-11-14 |
| 0091 | [Agents implement the tasks and every change is reviewed](0091-agents-implement-the-tasks-and-every-change-is-reviewed.md) | Accepted | 2026-12-17 |
| 0092 | [Every agent task is reviewed as a pull request through gh](0092-every-agent-task-is-reviewed-as-a-pull-request-through-gh.md) | Accepted (amended) | 2026-12-17 |
| 0093 | [Only dependent work waits for review](0093-only-dependent-work-waits-for-review.md) | Accepted (amended) | 2026-12-17 |
| 0094 | [Design decisions are settled in conversation, and Linear holds only implementation tasks](0094-design-decisions-are-settled-in-conversation-and-linear-holds-only-implementation-tasks.md) | Accepted | 2026-12-19 |
| 0099 | [An adversarial test agent follows each implementation task](0099-an-adversarial-test-agent-follows-each-implementation-task.md) | Accepted (amended) | 2026-12-19 |
| 0120 | [A demo script is tested by running it against the stack](0120-a-demo-script-is-tested-by-running-it-against-the-stack.md) | Accepted | 2026-12-21 |
| 0141 | [A change updates its docs page in the same pull request](0141-a-change-updates-its-docs-page-in-the-same-pull-request.md) | Accepted (amended) | 2026-12-25 |
| 0144 | [A new feature adds its documentation in the same pull request](0144-a-new-feature-adds-its-documentation-in-the-same-pull-request.md) | Accepted | 2026-12-26 |
| 0159 | [The health demo also checks the tailer's output](0159-the-health-demo-also-checks-the-tailers-output.md) | Accepted | 2026-12-28 |
| 0160 | [Each demo run has its own client name](0160-each-demo-run-has-its-own-client-name.md) | Accepted | 2026-12-28 |
| 0228 | [Scrolling on the Tailer page is checked by hand](0228-scrolling-on-the-tailer-page-is-checked-by-hand.md) | Accepted | 2026-12-29 |
| 0279 | [A pull request merges once every check has passed](0279-a-pull-request-merges-once-every-check-has-passed.md) | Accepted | 2026-12-30 |
