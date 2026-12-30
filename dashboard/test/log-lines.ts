import type { Level } from "@/tailer/parts"

export const time = "2026/12/29 14:02:07"

const id = "7d0c1b8e-52a4-4f0e-9a66-0f6f2f1f3a10"

type LogLine = {
  text: string
  level?: Level
  message: string
  fields: string[][]
}

function logged(
  level: Level | undefined,
  message: string,
  ...fields: [string, string][]
): LogLine {
  const written = fields.map(([key, value]) => ` ${key}=${value}`).join("")
  const opening = level ? `${time} ${level} ` : `${time} `
  return { text: opening + message + written, level, message, fields }
}

export const gateLines = [
  logged(
    "INFO",
    "gate server is up",
    ["address", "192.0.2.1:8080"],
    ["status_address", "192.0.2.1:9092"]
  ),
  logged("INFO", "gate server is down"),
  logged(
    "INFO",
    "Request Details: ",
    ["RequestID", id],
    ["method", "GET"],
    ["path", "/orders"],
    ["status", "200"],
    ["duration:", "2.511ms"]
  ),
  logged(
    "INFO",
    "bucket state",
    ["ip", "192.0.2.7"],
    ["bucket", "[██████░░░░]"],
    ["remaining", "6"],
    ["consumed", "4"],
    ["capacity", "10"],
    ["allowed", "true"]
  ),
  logged(
    "WARN",
    "circuit breaker state changed",
    ["route", "orders"],
    ["from", "closed"],
    ["to", "open"]
  ),
  logged("WARN", "route is unhealthy", ["route", "orders"]),
  logged("INFO", "route is healthy", ["route", "orders"]),
  logged("INFO", "route health is unknown", ["route", "orders"]),
  logged("WARN", "checker reports no health for route", ["route", "orders"]),
  logged("WARN", "polling the checker failed", [
    "err",
    String.raw`"Get \"http://checker.example:9091/health\": context deadline exceeded"`,
  ]),
  logged("INFO", "polling the checker works again"),
  logged(
    "ERROR",
    "upstream unreachable",
    ["RequestID", id],
    ["route", "orders"],
    ["upstream", "http://user:***@orders.example:8081"],
    [
      "err",
      String.raw`"Get \"http://orders.example:8081/orders?a=1\": dial tcp: lookup orders.example: no such host"`,
    ]
  ),
  logged(
    "ERROR",
    "upstream request failed",
    ["RequestID", id],
    ["route", "orders"],
    ["upstream", "http://orders.example:8081"],
    ["err", '"context canceled"']
  ),
  logged(
    "WARN",
    "upstream timed out",
    ["RequestID", id],
    ["route", "orders"],
    ["upstream", "http://orders.example:8081"],
    ["timeout", "2s"],
    ["err", '"net/http: timeout awaiting response headers"']
  ),
  logged(
    "ERROR",
    "rate limiter failed",
    ["error", '"dial tcp 192.0.2.9:6379: i/o timeout"'],
    ["ip", "192.0.2.7"],
    ["method", "GET"],
    ["path", '"/orders/a=b c"']
  ),
  logged(
    "ERROR",
    "Failed to refresh HTTP JWK Set from remote HTTP resource.",
    [
      "error",
      String.raw`"failed to perform HTTP request: Get \"http://issuer.example/jwks\": EOF"`,
    ],
    ["url", "http://issuer.example/jwks"]
  ),
  logged(
    "WARN",
    "request denied, signed token has no subject",
    ["method", "GET"],
    ["path", "/orders"]
  ),
  logged(
    "WARN",
    "request denied, signed token has no usable subject",
    ["error", '"sub is invalid: invalid type for claim"'],
    ["method", "GET"],
    ["path", "/orders"]
  ),
  logged("ERROR", "status server failed", [
    "err",
    '"accept tcp [::]:9092: use of closed network connection"',
  ]),
  logged(
    "ERROR",
    "panic while serving request",
    ["RequestID", id],
    ["error", '"runtime error: index out of range [3] with length 3"']
  ),
  logged("WARN", "writing response failed", [
    "err",
    '"write tcp 192.0.2.1:8080->192.0.2.7:51000: write: broken pipe"',
  ]),
]

export const otherLines = [
  logged("INFO", "Shutting down gatherer:"),
  logged("INFO", "Shutting down gatherer, results channel closed"),
  logged("INFO", "Shutting down worker..."),
  logged("INFO", "Shutting down worker, dropping result..."),
  logged("INFO", "Shutting down scheduler..."),
  logged("ERROR", "rendering results", [
    "error",
    '"write /dev/stdout: broken pipe"',
  ]),
  logged(
    "WARN",
    "redis: connection pool: failed to dial after 5 attempts: dial tcp 192.0.2.9:6379: i/o timeout"
  ),
  logged(
    undefined,
    "gate server: listen tcp :8080: bind: address already in use"
  ),
  logged(undefined, "DEBUG gate config loaded", ["config", '"{A:x B:y=z}"']),
  logged(undefined, "INFO+2 between levels", ["a", "1"]),
  logged(
    "INFO",
    "odd",
    ["empty", '""'],
    ['"my key"', '"a b"'],
    ["tab", String.raw`"a\tb"`],
    ["slash", String.raw`C:\x`],
    ["quote", String.raw`"say \"hi\""`],
    ["nl", String.raw`"a\nb"`],
    ["bidi", String.raw`"\u202ex"`]
  ),
  logged("INFO", ""),
  logged("INFO", "", ["a", "1"]),
]

export const checkerTable = [
  "round at 2026-12-29 16:02:06",
  "TARGET   STATUS  EXPECTED  RESULT       DURATION  ERROR",
  "billing  200     200       OK           3ms       ",
  'orders   -       200       UNREACHABLE  1.2ms     Get "http://orders.example:8081/health?a=1": dial tcp: lookup orders.example: no such host',
  "users    503     200       FAIL         2ms       ",
  "3 targets, 1 ok, 2 not ok",
  "no results",
  "\u001b[2mround at 2026-12-29 16:02:06\u001b[0m",
  "\u001b[32ma       200     200       OK      1ms       \u001b[0m",
]
