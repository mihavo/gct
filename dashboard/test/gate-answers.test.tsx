import { beforeEach, describe, expect, test } from "vitest"
import { advance } from "./dashboard"
import {
  expectCurrent,
  expectNoRows,
  expectUnreachableWithRows,
  failure,
  gateAnswer,
  gateReply,
  kinds,
  openGate,
  route,
} from "./gate"
import { setTimeZone } from "./reading"

beforeEach(() => setTimeZone("UTC"))

type Json = Record<string, unknown>

function edit(value: unknown, path: string, replace: (old: unknown) => unknown) {
  const copy = structuredClone(value) as Json
  const keys = path.split(".")
  const last = keys.pop()!
  const parent = keys.reduce((part, key) => part[key] as Json, copy)
  const replaced = replace(parent[last])
  if (replaced === undefined) {
    delete parent[last]
  } else {
    parent[last] = replaced
  }
  return copy
}

const ways = {
  forwarded: kinds.forwarded("orders"),
  "turned away": kinds["breaker open"]("orders"),
  testing: kinds.testing("orders"),
  "ready to test": kinds["ready to test"]("orders"),
}

const answers = Object.fromEntries(
  Object.entries(ways).map(([name, second]) => [
    name,
    gateAnswer([route("first"), second]),
  ])
) as Record<keyof typeof ways, object>

function broken(
  way: keyof typeof ways,
  path: string,
  what: string,
  replace: (old: unknown) => unknown
): [string, object] {
  return [
    `${path} of a route that is ${way} is ${what}`,
    edit(answers[way], path, replace),
  ]
}

const everywhere = [
  "now",
  "checker",
  "rate_limit",
  "rate_limit.bucket_size",
  "rate_limit.refill_tokens",
  "rate_limit.refill_per_ms",
  "routes",
  "routes.1",
  "routes.1.name",
  "routes.1.prefix",
  "routes.1.handling",
  "routes.1.health",
  "routes.1.breaker",
  "routes.1.breaker.state",
  "routes.1.settings",
  "routes.1.settings.upstream_timeout_ms",
  "routes.1.settings.retries",
  "routes.1.settings.retry_delay_ms",
  "routes.1.settings.breaker_failure_threshold",
  "routes.1.settings.breaker_open_ms",
]

const invalid: [string, object][] = [
  ...everywhere.flatMap((path) => [
    broken("forwarded", path, "null", () => null),
    broken("forwarded", path, "of another type", (old) =>
      typeof old === "string" ? 1 : "1"
    ),
    ...(path === "routes.1"
      ? []
      : [broken("forwarded", path, "missing", () => undefined)]),
  ]),
  ...["", "Fresh", "stale", "__proto__"].map((word) =>
    broken("forwarded", "checker", `"${word}"`, () => word)
  ),
  ...["", "Forwarded", "open", "constructor"].map((word) =>
    broken("forwarded", "routes.1.handling", `"${word}"`, () => word)
  ),
  ...["", "Healthy", "no-target", "not_used", "lost"].map((word) =>
    broken("forwarded", "routes.1.health", `"${word}"`, () => word)
  ),
  ...["", "Closed", "half_open", "ready"].map((word) =>
    broken("forwarded", "routes.1.breaker.state", `"${word}"`, () => word)
  ),
  ...["", "breaker", "Unhealthy", "forwarded"].map((word) =>
    broken("turned away", "routes.1.reason", `"${word}"`, () => word)
  ),
  broken("turned away", "routes.1.reason", "missing", () => undefined),
  broken("turned away", "routes.1.reason", "null", () => null),
  ...(["forwarded", "testing", "ready to test"] as const).map((way) =>
    broken(way, "routes.1.reason", "there", () => "unhealthy")
  ),
  broken("forwarded", "routes.1.breaker.failed_in_a_row", "missing", () => undefined),
  broken("forwarded", "routes.1.breaker.failed_in_a_row", "text", () => "2"),
  ...(["turned away", "testing", "ready to test"] as const).map((way) =>
    broken(way, "routes.1.breaker.failed_in_a_row", "there", () => 0)
  ),
  ...(["forwarded", "testing"] as const).map((way) =>
    broken(way, "routes.1.breaker.opened_at", "there", () => "2026-12-29T14:02:07Z")
  ),
  ...(["turned away", "ready to test"] as const).map((way) =>
    broken(way, "routes.1.breaker.opened_at", "missing", () => undefined)
  ),
  ...[
    "",
    "14:02:07",
    "2026-12-29",
    "2026-12-29T14:02:07",
    "2026-12-29T14:02:07+02:00",
    "2026-13-29T14:02:07Z",
  ].flatMap((time) => [
    broken("turned away", "routes.1.breaker.opened_at", `"${time}"`, () => time),
    broken("forwarded", "now", `"${time}"`, () => time),
  ]),
]

const text = (body: string, status = 200) => () =>
  new Response(body, {
    status,
    headers: { "Content-Type": "application/json" },
  })

const unusable: [string, () => Response][] = [
  ["is empty", text("")],
  ["is null", text("null")],
  ["is a list", text(JSON.stringify([gateAnswer()]))],
  ["is a word", text('"forwarded"')],
  ["is an empty object", text("{}")],
  ["stops in the middle", text(JSON.stringify(gateAnswer()).slice(0, -20))],
  ["is a page", text("<!doctype html><p>gate</p>")],
  ["is the checker's", text('{"stale":false,"targets":[]}')],
  ["has the status 500", failure],
  ["has the status 404", text(JSON.stringify(gateAnswer()), 404)],
  ["has the status 503", text(JSON.stringify(gateAnswer()), 503)],
]

const good = () => gateReply([route("first"), kinds.testing("orders")])

describe("an answer that isn't valid", () => {
  test("is told from the four valid ones", async () => {
    const { next } = await openGate(() => Response.json(answers.forwarded))
    for (const answer of Object.values(answers)) {
      await next(() => Response.json(answer))
      expect(expectCurrent().rows).toHaveLength(2)
    }
  })

  test.each([
    ...unusable,
    ...invalid.map(
      ([name, answer]) =>
        [name, () => Response.json(answer)] as [string, () => Response]
    ),
  ])("because it or its %s", async (_, answer) => {
    const { next } = await openGate(answer)
    expectNoRows()

    await next(good)
    const { rows } = expectCurrent()

    await next(answer)
    expect(expectUnreachableWithRows().rows).toEqual(
      rows.map((row) => ({ ...row, old: true }))
    )

    await next(good)
    expect(expectCurrent().rows).toEqual(rows)
  })

  test("also hides nothing when only one of many routes is wrong", async () => {
    const many = Array.from({ length: 30 }, (_, index) => route(`r-${index}`))
    const { next } = await openGate(many)
    await next([...many, { ...route("new"), health: "fine" }])

    expect(expectUnreachableWithRows().rows).toHaveLength(30)
  })
})

describe("a valid answer", () => {
  test("may have fields the page doesn't know", async () => {
    const extra = { more: { is: ["here"] } }
    await openGate(() =>
      gateReply(
        [{ ...kinds["breaker open"]("orders"), ...extra }].map((one) => ({
          ...one,
          breaker: { ...one.breaker, ...extra },
          settings: { ...one.settings, ...extra },
        })),
        extra
      )
    )
    expect(expectCurrent().selected).toBe("orders")
  })

  test.each(["2026-12-29T14:02:19.5Z", "2026-12-29T14:02:19.123456789Z"])(
    "may have parts of a second, as in %s",
    async (time) => {
      await openGate(() =>
        gateReply(
          [
            route("orders", {
              ...kinds["ready to test"]("orders"),
              breaker: { state: "open", opened_at: time },
            }),
          ],
          { now: time }
        )
      )
      expectCurrent()
    }
  )

  test("may have dozens of routes", async () => {
    const many = Array.from({ length: 60 }, (_, index) =>
      kinds[index % 3 ? "forwarded" : "testing"](`route-${index}`)
    )
    await openGate(many.toReversed())
    expect(expectCurrent().rows).toHaveLength(60)
    await advance(2000)
    expectCurrent()
  })
})
