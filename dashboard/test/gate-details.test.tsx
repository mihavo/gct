import { beforeEach, describe, expect, test } from "vitest"
import { hideTab, showTab } from "./dashboard"
import {
  classesIn,
  details,
  expectCurrent,
  expectOld,
  expectUnreachableWithRows,
  failure,
  gateReply,
  kindNames,
  kinds,
  openGate,
  partOf,
  readDetails,
  route,
  row,
  stepElements,
  type FakeRoute,
  type Kind,
  type StepRead,
} from "./gate"
import { readable, setTimeZone } from "./reading"
import { clickWithMouse } from "./toolbar"

beforeEach(() => setTimeZone("UTC"))

type Settings = FakeRoute["settings"]

function withSettings(settings: Partial<Settings>, changes: object = {}) {
  const one = route("orders", changes)
  return { ...one, settings: { ...one.settings, ...settings } }
}

const breakers = {
  closed: { state: "closed", failed_in_a_row: 2 },
  open: { state: "open", opened_at: "2026-12-29T14:02:07Z" },
  "open with its time over": { state: "open", opened_at: "2026-12-29T14:00:07Z" },
  "half-open": { state: "half-open" },
}

type BreakerName = keyof typeof breakers

type Said = {
  handling: string
  code?: string
  breakerStep: StepRead
  upstreamStep: StepRead
  box: { state: string; value: string[] }
}

const reached: Record<BreakerName, { gate: object; now: Said; before: Said }> = {
  closed: {
    gate: { handling: "forwarded" },
    now: {
      handling: "Forwarded",
      breakerStep: ["Breaker", "check", "closed", "passed"],
      upstreamStep: ["Upstream", "check", "", "reached"],
      box: { state: "Closed", value: ["2 of 5", "failures in a row"] },
    },
    before: {
      handling: "Was forwarded",
      breakerStep: ["Breaker", "check", "was closed", "was passed"],
      upstreamStep: ["Upstream", "check", "", "was reached"],
      box: { state: "Was closed", value: ["2 of 5", "failures in a row"] },
    },
  },
  open: {
    gate: { handling: "turned_away", reason: "breaker_open" },
    now: {
      handling: "Turned away: breaker open",
      code: "503",
      breakerStep: ["Breaker", "handling", "open", "requests stop here"],
      upstreamStep: ["Upstream", "dashed", "", "not reached"],
      box: { state: "Open", value: ["18s left"] },
    },
    before: {
      handling: "Was turned away: breaker open",
      code: "503",
      breakerStep: ["Breaker", "handling", "was open", "requests stopped here"],
      upstreamStep: ["Upstream", "dashed", "", "was not reached"],
      box: { state: "Was open", value: ["Opened at 14:02:07"] },
    },
  },
  "open with its time over": {
    gate: { handling: "ready_to_test" },
    now: {
      handling: "Ready to test",
      breakerStep: ["Breaker", "handling", "ready to test", ""],
      upstreamStep: ["Upstream", "handling", "next request", ""],
      box: { state: "Open", value: ["Ready to test"] },
    },
    before: {
      handling: "Was ready to test",
      breakerStep: ["Breaker", "handling", "was ready to test", ""],
      upstreamStep: ["Upstream", "handling", "next request", ""],
      box: {
        state: "Was open",
        value: ["Was ready to test", "Opened at 14:00:07"],
      },
    },
  },
  "half-open": {
    gate: { handling: "testing" },
    now: {
      handling: "Testing",
      breakerStep: ["Breaker", "handling", "half-open", ""],
      upstreamStep: ["Upstream", "handling", "one request", ""],
      box: { state: "Half-open", value: ["Testing", "One client request"] },
    },
    before: {
      handling: "Was testing",
      breakerStep: ["Breaker", "handling", "was half-open", ""],
      upstreamStep: ["Upstream", "handling", "one request", ""],
      box: {
        state: "Was half-open",
        value: ["Was testing", "One client request"],
      },
    },
  },
}

const unhealthyBoxes: Record<BreakerName, [now: Said["box"], before: Said["box"]]> = {
  closed: [
    { state: "Closed, not in use", value: ["2 of 5", "failures in a row"] },
    { state: "Was closed, not in use", value: ["2 of 5", "failures in a row"] },
  ],
  open: [
    { state: "Open, not in use", value: ["18s left"] },
    { state: "Was open, not in use", value: ["Opened at 14:02:07"] },
  ],
  "open with its time over": [
    { state: "Open, not in use", value: [] },
    { state: "Was open, not in use", value: ["Opened at 14:00:07"] },
  ],
  "half-open": [
    { state: "Half-open, not in use", value: [] },
    { state: "Was half-open, not in use", value: [] },
  ],
}

const healthSteps: [
  checker: string,
  health: string,
  now: StepRead,
  before: StepRead,
][] = [
  [
    "fresh",
    "healthy",
    ["Health", "check", "healthy", "passed"],
    ["Health", "check", "was healthy", "was passed"],
  ],
  [
    "fresh",
    "unknown",
    ["Health", "check", "unknown", "passed"],
    ["Health", "check", "was unknown", "was passed"],
  ],
  [
    "fresh",
    "no_target",
    ["Health", "check", "no target", "passed"],
    ["Health", "check", "had no target", "was passed"],
  ],
  [
    "lost",
    "unknown",
    ["Health", "check", "unknown", "passed"],
    ["Health", "check", "was unknown", "was passed"],
  ],
  [
    "not_used",
    "unknown",
    ["Health", "empty", "not used", ""],
    ["Health", "empty", "was not used", ""],
  ],
]

const breakerNames = Object.keys(breakers) as BreakerName[]

const firstSteps: [now: StepRead[], before: StepRead[]] = [
  [
    ["Rate limit", "empty", "", "depends on the caller"],
    ["Route", "check", "/orders", "passed"],
  ],
  [
    ["Rate limit", "empty", "", "depended on the caller"],
    ["Route", "check", "/orders", "was passed"],
  ],
]

describe("the request path and the breaker", () => {
  test.each(
    healthSteps.flatMap(([checker, health, now, before]) =>
      breakerNames.map((name) => ({ checker, health, name, now, before }))
    )
  )(
    "with a checker that is $checker, $health and a breaker that is $name",
    async ({ checker, health, name, now, before }) => {
      const expected = reached[name]
      const { next } = await openGate(() =>
        gateReply(
          [
            route("orders", {
              ...expected.gate,
              health,
              breaker: breakers[name],
            }),
          ],
          { checker }
        )
      )
      const said = ({ handling, code, breakerStep, upstreamStep, box }: Said) => ({
        handling,
        code,
        box,
        after: [breakerStep, upstreamStep],
      })
      const read = () => {
        const { handling, code, steps, box } = readDetails()!
        const { state, value } = box
        return {
          first: steps.slice(0, 3),
          said: { handling, code, box: { state, value }, after: steps.slice(3) },
        }
      }

      expectCurrent()
      expect(read()).toEqual({
        first: [...firstSteps[0], now],
        said: said(expected.now),
      })

      await next(failure)
      expectUnreachableWithRows()
      expect(read()).toEqual({
        first: [...firstSteps[1], before],
        said: said(expected.before),
      })
    }
  )

  test.each(breakerNames)(
    "of an unhealthy route stop at health when its breaker is %s",
    async (name) => {
      const { next } = await openGate([
        route("orders", {
          handling: "turned_away",
          reason: "unhealthy",
          health: "unhealthy",
          breaker: breakers[name],
        }),
      ])
      const [now, before] = unhealthyBoxes[name]

      expectCurrent()
      expect(readDetails()).toMatchObject({
        handling: "Turned away: unhealthy",
        code: "503",
        steps: [
          ...firstSteps[0],
          ["Health", "handling", "unhealthy", "requests stop here"],
          ["Breaker", "dashed", "", "not reached"],
          ["Upstream", "dashed", "", "not reached"],
        ],
        box: now,
      })

      await next(failure)
      expectUnreachableWithRows()
      expect(readDetails()).toMatchObject({
        handling: "Was turned away: unhealthy",
        code: "503",
        steps: [
          ...firstSteps[1],
          ["Health", "handling", "was unhealthy", "requests stopped here"],
          ["Breaker", "dashed", "", "was not reached"],
          ["Upstream", "dashed", "", "was not reached"],
        ],
        box: before,
      })
    }
  )

  test.each<[string, object, string[], string]>([
    [
      "turned away for the breaker though unhealthy",
      {
        handling: "turned_away",
        reason: "breaker_open",
        health: "unhealthy",
        breaker: breakers.open,
      },
      ["empty", "check", "check", "handling", "dashed"],
      "Open",
    ],
    [
      "turned away for its health though healthy",
      { handling: "turned_away", reason: "unhealthy", breaker: breakers.open },
      ["empty", "check", "handling", "dashed", "dashed"],
      "Open, not in use",
    ],
    [
      "forwarded though unhealthy",
      { health: "unhealthy" },
      ["empty", "check", "check", "check", "check"],
      "Closed",
    ],
    [
      "forwarded though its breaker is open",
      { breaker: breakers.open },
      ["empty", "check", "check", "check", "check"],
      "Open",
    ],
    [
      "ready to test though its breaker's time isn't over",
      { handling: "ready_to_test", breaker: breakers.open },
      ["empty", "check", "check", "handling", "handling"],
      "Open",
    ],
  ])(
    "follow the gate's handling and reason: %s",
    async (_, changes, marks, state) => {
      await openGate([route("orders", changes)])
      expectCurrent()
      expect(readDetails()!.steps.map(([, mark]) => mark)).toEqual(marks)
      expect(readDetails()!.box.state).toBe(state)
    }
  )

  test.each(["testing", "ready to test"] as const)(
    "of a route that is %s never say that every request passes",
    async (kind) => {
      const { next } = await openGate([kinds[kind]("orders")])
      for (const answer of [failure, failure]) {
        const [breaker, upstream] = stepElements().slice(3)
        for (const { state, mark } of [breaker, upstream]) {
          expect(state.textContent).not.toMatch(/passed|reached|closed/)
          expect(classesIn(mark)).not.toMatch(/healthy/)
        }
        expect(partOf("Breaker").textContent).not.toMatch(/ of |left|closed/i)
        await next(answer)
      }
    }
  )
})

describe("the steps", () => {
  test("are heard as five names, each with its state", async () => {
    const { next } = await openGate([kinds["unhealthy with an open breaker"]("a")])
    const heard = () =>
      Array.from(readable(partOf("Request path")).children, (step) =>
        Array.from(step.children, (part) => part.textContent)
      )
    expect(heard()).toEqual([
      ["Rate limit", "depends on the caller"],
      ["Route", "/a, passed"],
      ["Health", "unhealthy, requests stop here"],
      ["Breaker", "not reached"],
      ["Upstream", "not reached"],
    ])
    await next([kinds.testing("a")])
    expect(heard().slice(2)).toEqual([
      ["Health", "healthy, passed"],
      ["Breaker", "half-open"],
      ["Upstream", "one request"],
    ])
    await next([kinds["ready to test"]("a")])
    expect(heard().slice(3)).toEqual([
      ["Breaker", "ready to test"],
      ["Upstream", "next request"],
    ])
    await next(failure)
    expect(heard()).toEqual([
      ["Rate limit", "depended on the caller"],
      ["Route", "/a, was passed"],
      ["Health", "was healthy, was passed"],
      ["Breaker", "was ready to test"],
      ["Upstream", "next request"],
    ])
  })

  const colors: Record<Kind, string[]> = {
    forwarded: ["none", "green", "green", "green", "green"],
    "forwarded after failures": ["none", "green", "green", "green", "green"],
    "forwarded with unknown health": ["none", "green", "green", "green", "green"],
    "forwarded without a target": ["none", "green", "green", "green", "green"],
    unhealthy: ["none", "green", "red", "none", "none"],
    "unhealthy with an open breaker": ["none", "green", "red", "none", "none"],
    "unhealthy with a half-open breaker": ["none", "green", "red", "none", "none"],
    "breaker open": ["none", "green", "green", "red", "none"],
    testing: ["none", "green", "green", "yellow", "yellow"],
    "ready to test": ["none", "green", "green", "yellow", "yellow"],
  }

  function colorOf(element: Element | null) {
    const classes = element ? classesIn(element) : ""
    const found = [
      ["red", /\bborder-destructive\b/],
      ["yellow", /\bborder-unknown\b/],
      ["green", /\bborder-healthy\b/],
    ].filter(([, color]) => (color as RegExp).test(classes))
    expect(found.length).toBeLessThanOrEqual(1)
    return found[0]?.[0] ?? "none"
  }

  test.each(kindNames)(
    "of a route that is %s have their colors only while it is current",
    async (kind) => {
      const { next } = await openGate([kinds[kind]("orders")])
      const marks = () => stepElements().map(({ mark }) => colorOf(mark))
      const lines = () => stepElements().map(({ line }) => colorOf(line))
      expect(marks()).toEqual(colors[kind])
      expect(lines()).toEqual(
        colors[kind].map((color, index) =>
          index === 4 || color === "red" ? "none" : color
        )
      )
      await next(failure)
      expect([...marks(), ...lines()]).toEqual(Array(10).fill("none"))
    }
  )

  test("differ in shape and not only in color, also when old", async () => {
    const look = (index: number) => {
      const { mark } = stepElements()[index]
      const corners = /rounded-\S+/.exec(mark.className)![0]
      const dashed = /border-dashed/.test(mark.className)
      return `${corners} ${dashed} ${mark.innerHTML}`
    }
    const { next } = await openGate([])
    for (const old of [false, true]) {
      const looks: string[] = []
      for (const [kind, indexes] of [
        ["forwarded", [0, 1]],
        ["breaker open", [3, 4]],
        ["testing", [3]],
        ["ready to test", [3]],
      ] as const) {
        await next([kinds[kind]("orders")])
        if (old) {
          await next(failure)
          expectOld()
        }
        looks.push(...indexes.map(look))
      }
      expect(new Set(looks).size).toBe(6)
    }
  })

  test("have a square only where requests stop", async () => {
    const { next } = await openGate([])
    for (const kind of kindNames) {
      await next([kinds[kind]("orders")])
      const squares = stepElements().map(
        ({ mark }) => !/\brounded-full\b/.test(mark.className)
      )
      expect(squares).toEqual(colors[kind].map((color) => color === "red"))
    }
  })

  test("have a line that is dashed from where requests stop", async () => {
    const { next } = await openGate([])
    for (const [kind, dashed] of [
      ["forwarded", [false, false, false, false]],
      ["testing", [false, false, false, false]],
      ["ready to test", [false, false, false, false]],
      ["breaker open", [false, false, false, true]],
      ["unhealthy", [false, false, true, true]],
    ] as const) {
      await next([kinds[kind]("orders")])
      const lines = stepElements().map(({ line }) => line)
      expect(lines.pop()).toBeNull()
      expect(
        lines.map((line) => /\bborder-dashed\b/.test(line!.className))
      ).toEqual(dashed)
    }
  })
})

describe("the breaker's box", () => {
  const box = () => partOf("Breaker").className
  const fill = () =>
    partOf("Breaker").querySelector("[style]")!.getAttribute("class")

  test.each<[Kind, RegExp]>([
    ["breaker open", /\bbg-destructive-soft\b/],
    ["testing", /\bbg-unknown-soft\b/],
    ["ready to test", /\bbg-unknown-soft\b/],
  ])("has a color of its own for a route that is %s", async (kind, color) => {
    const { next } = await openGate([kinds[kind]("orders")])
    expect(box()).toMatch(color)
    await next([kinds.forwarded("orders")])
    expect(box()).not.toMatch(/destructive|unknown/)
  })

  test.each([
    "unhealthy",
    "unhealthy with an open breaker",
    "unhealthy with a half-open breaker",
  ] as const)("is dashed and grey for a route that is %s", async (kind) => {
    const { next } = await openGate([kinds[kind]("orders")])
    expect(box()).toMatch(/\bborder-dashed\b/)
    expect(classesIn(partOf("Breaker"))).not.toMatch(/destructive|unknown/)
    await next([kinds["breaker open"]("orders")])
    expect(box()).not.toMatch(/\bborder-dashed\b/)
    expect(fill()).toMatch(/\bbg-destructive\b/)
  })
})

describe("the failures in a row", () => {
  const failed = (count: number, breaker_failure_threshold: number) => [
    withSettings(
      { breaker_failure_threshold },
      { breaker: { state: "closed", failed_in_a_row: count } }
    ),
  ]

  test.each<[number, number, string, number[]]>([
    [0, 1, "1 failure", [0]],
    [0, 2, "2 failures in a row", [0, 0]],
    [1, 2, "2 failures in a row", [100, 0]],
    [4, 5, "5 failures in a row", [100, 100, 100, 100, 0]],
    [7, 8, "8 failures in a row", [100, 100, 100, 100, 100, 100, 100, 0]],
    [0, 100, "100 failures in a row", [0]],
    [1, 100, "100 failures in a row", [1]],
    [99, 100, "100 failures in a row", [99]],
    [999_999, 1_000_000, "1000000 failures in a row", [99.9999]],
  ])("are %i of %i", async (count, threshold, setting, bars) => {
    const { next } = await openGate(failed(count, threshold))
    for (const old of [false, true]) {
      const { box, settings } = readDetails()!
      expect(box.value).toEqual([`${count} of ${threshold}`, "failures in a row"])
      expect(settings[3]).toBe(setting)
      expect(box.bars).toHaveLength(bars.length)
      bars.forEach((bar, index) => expect(box.bars[index]).toBeCloseTo(bar, 3))
      if (!old) {
        await next(failure)
        expectOld()
      }
    }
  })

  test("never fill more than the bar", async () => {
    const { next } = await openGate(failed(9, 5))
    expect(expectCurrent().rows[0].breaker).toBe("closed, 9 of 5")
    expect(readDetails()!.box).toMatchObject({
      value: ["9 of 5", "failures in a row"],
      bars: [100, 100, 100, 100, 100],
    })
    await next(failed(250, 100))
    expect(readDetails()!.box.bars).toEqual([100])
  })
})

describe("the settings", () => {
  const second = 1000
  const minute = 60 * second
  const hour = 60 * minute

  test.each([
    [0, "0ms"],
    [1, "1ms"],
    [100, "100ms"],
    [999, "999ms"],
    [1000, "1s"],
    [1001, "1.001s"],
    [1010, "1.01s"],
    [1100, "1.1s"],
    [1201, "1.201s"],
    [1500, "1.5s"],
    [8030, "8.03s"],
    [10_000, "10s"],
    [32_768, "32.768s"],
    [59_999, "59.999s"],
    [minute, "1m"],
    [minute + 1, "1m 0.001s"],
    [90_000, "1m 30s"],
    [90_300, "1m 30.3s"],
    [hour - 1, "59m 59.999s"],
    [hour, "1h"],
    [hour + 1, "1h 0.001s"],
    [hour + second, "1h 1s"],
    [hour + 30 * minute, "1h 30m"],
    [hour + 2 * minute + 3 * second + 4, "1h 2m 3.004s"],
    [24 * hour, "24h"],
    [49 * hour + minute + 500, "49h 1m 0.5s"],
    [Number.MAX_SAFE_INTEGER, "2501999792h 59m 0.991s"],
  ])("show %i ms as %s", async (length, text) => {
    const { next } = await openGate([
      withSettings({
        upstream_timeout_ms: length,
        retry_delay_ms: length + second,
        breaker_open_ms: length + second,
      }),
    ])
    expect(readDetails()!.settings[0]).toBe(text)
    await next([withSettings({ retry_delay_ms: length })])
    expect(readDetails()!.settings).toEqual([
      "10s",
      "2",
      text,
      "5 failures in a row",
      "30s",
    ])
    await next([withSettings({ breaker_open_ms: length })])
    expect(readDetails()!.settings[4]).toBe(text)
  })

  test("lose no millisecond of any length", async () => {
    const units = { h: 3_600_000, m: 60_000, s: 1000, ms: 1 }
    const { next } = await openGate([])
    let seed = 11
    const random = (below: number) => {
      seed = (seed * 48271) % 2147483647
      return seed % below
    }
    for (let turn = 0; turn < 60; turn++) {
      const lengths = [70_000, 4_000_000, 400_000_000].map(random)
      const [upstream_timeout_ms, retry_delay_ms, breaker_open_ms] = lengths
      await next([
        withSettings({ upstream_timeout_ms, retry_delay_ms, breaker_open_ms }),
      ])
      const { settings } = readDetails()!
      const read = [settings[0], settings[2], settings[4]].map((text) =>
        text.split(" ").reduce((sum, part) => {
          const [, amount, unit] = /^([\d.]+)(h|ms|m|s)$/.exec(part)!
          return sum + Number(amount) * units[unit as keyof typeof units]
        }, 0)
      )
      expect(read.map(Math.round)).toEqual(lengths)
    }
  })

  test("are the route's own and stay when the data is old", async () => {
    const { next } = await openGate([
      withSettings({
        upstream_timeout_ms: 2500,
        retries: 0,
        retry_delay_ms: 50,
        breaker_failure_threshold: 1,
        breaker_open_ms: 90_000,
      }),
      route("stock"),
    ])
    const own = ["2.5s", "0", "50ms", "1 failure", "1m 30s"]
    const others = ["10s", "2", "100ms", "5 failures in a row", "30s"]
    expect(readDetails()!.settings).toEqual(own)
    clickWithMouse(row("stock"))
    expect(readDetails()!.settings).toEqual(others)
    await next(failure)
    expect(readDetails()!.settings).toEqual(others)
    clickWithMouse(row("orders"))
    expect(readDetails()!.settings).toEqual(own)
  })
})

describe("the rate limit", () => {
  test.each([
    [10, 1, 1000, "Burst of 10, then 1 per second"],
    [10, 5, 200, "Burst of 10, then 5 per 200ms"],
    [1, 1, 60_000, "Burst of 1, then 1 per minute"],
    [20, 7, 1500, "Burst of 20, then 7 per 1.5s"],
    [100, 100, 3_600_000, "Burst of 100, then 100 per hour"],
    [3, 1, 1, "Burst of 3, then 1 per 1ms"],
    [3, 2, 1001, "Burst of 3, then 2 per 1.001s"],
    [3, 2, 2000, "Burst of 3, then 2 per 2s"],
    [3, 2, 90_000, "Burst of 3, then 2 per 1m 30s"],
    [3, 2, 86_400_000, "Burst of 3, then 2 per 24h"],
  ])(
    "of %i, %i and %i ms is %j",
    async (bucket_size, refill_tokens, refill_per_ms, text) => {
      const rate_limit = { bucket_size, refill_tokens, refill_per_ms }
      const { next } = await openGate(() =>
        gateReply(undefined, { rate_limit })
      )
      expect(readDetails()!.rateLimit).toBe(text)
      clickWithMouse(row("stock"))
      expect(readDetails()!.rateLimit).toBe(text)
      await next(failure)
      expectOld()
      expect(readDetails()!.rateLimit).toBe(text)
    }
  )
})

describe("the details show", () => {
  test.each([
    "<img src=x onerror=alert(1)>",
    "&amp;",
    "a & b",
    "orders-".repeat(80),
    "παραγγελίες",
    "הזמנות",
    "注文",
    "🐝",
    "__proto__",
    "Closed, not in use",
  ])("the name and the prefix %j as they are", async (text) => {
    const { next } = await openGate([route(text, { prefix: `/${text}` })])
    for (const old of [false, true]) {
      expect(readDetails()).toMatchObject({ name: text, prefix: `/${text}` })
      expect(readDetails()!.steps[1][2]).toBe(`/${text}`)
      expect(details()!.querySelector("img")).toBeNull()
      if (!old) {
        await next(failure)
        expectOld()
      }
    }
  })

  test("no upstream address and no caller, not even hidden", async () => {
    const secrets = {
      location: "http://user:s3cret@upstream.test:8080/x",
      upstream: "http://user:s3cret@upstream.test:8080/x",
      callers: [{ ip: "192.0.2.7", tokens: 3 }],
    }
    const { next } = await openGate(() =>
      gateReply(
        [
          {
            ...kinds["breaker open"]("orders"),
            ...secrets,
            settings: { ...route("orders").settings, ...secrets },
          },
        ],
        { ...secrets, rate_limit: { bucket_size: 10, refill_tokens: 1, refill_per_ms: 1000, ...secrets } }
      )
    )
    for (const old of [false, true]) {
      expect(readDetails()!.name).toBe("orders")
      expect(document.documentElement.outerHTML).not.toMatch(
        /s3cret|upstream\.test|192\.0\.2\.7/
      )
      if (!old) {
        await next(failure)
        expectOld()
      }
    }
  })

  test("no button to another page and no claim about the rate limit", async () => {
    const { next } = await openGate([])
    for (const kind of kindNames) {
      await next([kinds[kind]("orders")])
      expectCurrent()
      expect(document.body.textContent).not.toMatch(
        /Show in|\bapplied\b|limited|caller has|tokens? left/i
      )
      expect(stepElements()[0].state.textContent).toBe("depends on the caller")
    }
  })

  test("the same however the data got old", async () => {
    const { next } = await openGate([kinds["breaker open"]("orders")])
    await hideTab()
    expectOld()
    const hidden = details()!.outerHTML
    await showTab()
    await next([kinds["breaker open"]("orders")])
    expectCurrent()
    await next(failure)
    expectUnreachableWithRows()
    expect(details()!.outerHTML).toBe(hidden)
  })
})
