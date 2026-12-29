import { beforeEach, describe, expect, test } from "vitest"
import { hideTab } from "./dashboard"
import {
  adrExample,
  classesIn,
  expectCurrent,
  expectOld,
  expectUnreachableWithRows,
  failure,
  gateReply,
  kindNames,
  kinds,
  mixed,
  mixedInOrder,
  names,
  openGate,
  readGate,
  route,
  row,
  words,
  type FakeRoute,
  type Kind,
} from "./gate"
import { setTimeZone } from "./reading"

beforeEach(() => setTimeZone("UTC"))

const texts: Record<Kind, [handling: string, health: string, breaker: string]> =
  {
    forwarded: ["Forwarded", "healthy", "closed, 0 of 5"],
    "forwarded after failures": ["Forwarded", "healthy", "closed, 3 of 5"],
    "forwarded with unknown health": ["Forwarded", "unknown", "closed, 0 of 5"],
    "forwarded without a target": ["Forwarded", "no target", "closed, 0 of 5"],
    unhealthy: ["Turned away: unhealthy", "unhealthy", "closed, 2 of 5"],
    "unhealthy with an open breaker": [
      "Turned away: unhealthy",
      "unhealthy",
      "open",
    ],
    "unhealthy with a half-open breaker": [
      "Turned away: unhealthy",
      "unhealthy",
      "half-open",
    ],
    "breaker open": ["Turned away: breaker open", "healthy", "open"],
    testing: ["Testing", "healthy", "half-open"],
    "ready to test": ["Ready to test", "healthy", words.breakerReadyToTest],
  }

function look(name: string) {
  const item = row(name).closest("li")!
  return Array.from(item.querySelectorAll("svg"), (shape) =>
    shape.innerHTML.replaceAll(/ class="[^"]*"/g, "")
  )
}

describe("a route", () => {
  test("is shown as in the example of the decision record", async () => {
    await openGate(
      () =>
        new Response(adrExample, {
          headers: { "Content-Type": "application/json" },
        })
    )

    expect(expectCurrent()).toMatchObject({
      selected: "payments",
      updated: "now",
      groups: [{ title: "Needs attention", names: ["payments"] }],
      rows: [
        {
          name: "payments",
          prefix: "/payments",
          handling: "Turned away: breaker open",
          health: "healthy",
          breaker: "open",
        },
      ],
    })
  })

  test.each(kindNames)(
    "that is %s says so while the data is current and when it is old",
    async (kind) => {
      const [handling, health, breaker] = texts[kind]
      const { next } = await openGate([kinds[kind]("orders")])
      const said = { name: "orders", handling, health, breaker }
      expect(expectCurrent().rows).toMatchObject([{ ...said, old: false }])

      await next(failure)
      expect(expectUnreachableWithRows().rows).toMatchObject([
        { ...said, old: true },
      ])
    }
  )

  test("shows its count out of its own threshold", async () => {
    const { settings } = route("a")
    const having = (name: string, failed: number, threshold: number) =>
      route(name, {
        breaker: { state: "closed", failed_in_a_row: failed },
        settings: { ...settings, breaker_failure_threshold: threshold },
      })
    await openGate([having("a", 0, 1), having("b", 2, 3), having("c", 99, 100)])

    expect(expectCurrent().rows.map(({ breaker }) => breaker)).toEqual([
      "closed, 0 of 1",
      "closed, 2 of 3",
      "closed, 99 of 100",
    ])
  })

  test("can have a prefix that isn't its name", async () => {
    await openGate([
      route("root", { prefix: "/" }),
      route("deep", { prefix: "/api/v2/<b>&amp;" }),
    ])

    expect(expectCurrent().rows.map(({ prefix }) => prefix)).toEqual([
      "/api/v2/<b>&amp;",
      "/",
    ])
  })
})

describe("the shapes", () => {
  test("differ for each handling and each breaker, not only in color", async () => {
    await openGate([
      kinds.forwarded("a"),
      kinds["breaker open"]("b"),
      kinds.testing("c"),
      kinds["ready to test"]("d"),
    ])
    const [a, b, c, d] = ["a", "b", "c", "d"].map(look)

    expect(new Set([a[0], b[0], c[0], d[0]]).size).toBe(4)
    expect(new Set([a[2], b[2], c[2]]).size).toBe(3)
  })

  test("differ for each health, also when the data is old", async () => {
    const page = await openGate([
      kinds.forwarded("a"),
      kinds.unhealthy("b"),
      kinds["forwarded with unknown health"]("c"),
      kinds["forwarded without a target"]("d"),
    ])
    const healthShapes = () =>
      new Set(["a", "b", "c", "d"].map((name) => look(name)[1]))
    expect(healthShapes().size).toBe(4)

    await page.next(failure)
    expectOld()
    expect(healthShapes().size).toBe(4)
  })

  test("differ for a checker that is lost and one that isn't used", async () => {
    const unknown = [kinds["forwarded with unknown health"]("a")]
    const page = await openGate(() => gateReply(unknown, { checker: "lost" }))
    const lost = look("a")[1]
    await page.next(() => gateReply(unknown, { checker: "not_used" }))

    expect(look("a")[1]).not.toBe(lost)
  })

  test("are red only for a route that is turned away", async () => {
    await openGate(kindNames.map((kind) => kinds[kind](kind)))
    for (const kind of kindNames) {
      const handling = row(kind).closest("li")!.firstElementChild!
      expect(/destructive/.test(classesIn(handling))).toBe(
        texts[kind][0].startsWith("Turned away")
      )
    }
  })
})

describe("the health of every route", () => {
  const routes = [
    kinds["forwarded with unknown health"]("a"),
    route("b", {
      handling: "turned_away",
      reason: "breaker_open",
      health: "unknown",
      breaker: { state: "open", opened_at: "2026-12-29T14:02:07Z" },
    }),
  ]

  test.each([
    ["fresh", "unknown"],
    ["lost", "unknown"],
    ["not_used", "not used"],
  ])("with a checker that is %s is %s", async (checker, health) => {
    const { next } = await openGate(() => gateReply(routes, { checker }))
    const healths = (rows: { health: string }[]) =>
      rows.map(({ health }) => health)
    expect(healths(expectCurrent().rows)).toEqual([health, health])

    await next(failure)
    expect(healths(expectOld().rows)).toEqual([health, health])
  })

  test("follows the checker from one answer to the next", async () => {
    const { next } = await openGate(() => gateReply(routes))
    for (const [checker, health] of [
      ["not_used", "not used"],
      ["lost", "unknown"],
      ["fresh", "unknown"],
      ["not_used", "not used"],
    ]) {
      await next(() => gateReply(routes, { checker }))
      expect(expectCurrent().rows[0].health).toBe(health)
    }
  })
})

describe("the handling", () => {
  const long = "2026-12-29T13:00:00Z"
  const justNow = "2026-12-29T14:02:19Z"

  test.each<[string, string, Partial<FakeRoute>]>([
    [
      "turned away though the breaker's time is over",
      "Turned away: breaker open",
      {
        handling: "turned_away",
        reason: "breaker_open",
        breaker: { state: "open", opened_at: long },
      },
    ],
    [
      "ready to test though the breaker's time isn't over",
      "Ready to test",
      {
        handling: "ready_to_test",
        breaker: { state: "open", opened_at: justNow },
      },
    ],
    [
      "turned away for its health though the breaker is open",
      "Turned away: unhealthy",
      {
        handling: "turned_away",
        reason: "unhealthy",
        health: "unhealthy",
        breaker: { state: "open", opened_at: justNow },
      },
    ],
    [
      "forwarded though the count is at the threshold",
      "Forwarded",
      { breaker: { state: "closed", failed_in_a_row: 5 } },
    ],
  ])("is the gate's own: %s", async (_, handling, changes) => {
    await openGate([route("orders", changes)])

    expect(expectCurrent().rows[0].handling).toBe(handling)
  })

  test("doesn't change by itself when the breaker's time ends between two answers", async () => {
    const ending = route("orders", {
      handling: "turned_away",
      reason: "breaker_open",
      breaker: { state: "open", opened_at: "2026-12-29T14:01:50Z" },
    })
    const page = await openGate([ending])
    page.slowServerBy(4999)
    for (let time = 0; time < 26; time++) {
      expect(expectCurrent().rows[0].handling).toBe("Turned away: breaker open")
      await page.next([ending])
    }
  })
})

describe("the groups", () => {
  test("hold the routes by name, whatever the gate's order is", async () => {
    const { next } = await openGate(mixed)
    expect(names()).toEqual(mixedInOrder)
    await next(mixed.toReversed())

    expect(expectCurrent().groups).toEqual([
      { title: "Needs attention", names: mixedInOrder.slice(0, 4) },
      { title: "Forwarding", names: mixedInOrder.slice(4) },
    ])
  })

  test.each(kindNames)("hold a route that is %s alone", async (kind) => {
    await openGate([kinds[kind]("orders")])

    expect(expectCurrent().groups).toEqual([
      {
        title: kind.startsWith("forwarded") ? "Forwarding" : "Needs attention",
        names: ["orders"],
      },
    ])
  })

  test("sort numbers in names as numbers and ignore the urgency", async () => {
    const order = ["api-1", "api-2", "api-10", "Billing", "éclair", "zoo"]
    await openGate([
      kinds["ready to test"]("api-2"),
      kinds.unhealthy("zoo"),
      kinds.testing("api-10"),
      kinds["breaker open"]("éclair"),
      kinds.testing("Billing"),
      kinds["ready to test"]("api-1"),
    ])
    expect(names()).toEqual(order)
  })

  test("keep a route in place from open to ready, testing and open again", async () => {
    const at = (kind: Kind) => [
      kinds.unhealthy("a"),
      kinds[kind]("m"),
      kinds.testing("z"),
      kinds.forwarded("b"),
    ]
    const { next } = await openGate(at("breaker open"))
    for (const kind of [
      "ready to test",
      "testing",
      "breaker open",
      "unhealthy with an open breaker",
      "ready to test",
    ] as const) {
      await next(at(kind))
      expectCurrent()
      expect(names()).toEqual(["a", "m", "z", "b"])
    }
    await next(at("forwarded"))
    expectCurrent()
    expect(names()).toEqual(["a", "z", "b", "m"])
  })

  test("agree with the header for any mix of routes", async () => {
    const { next } = await openGate([])
    let seed = 7
    const random = (below: number) => {
      seed = (seed * 48271) % 2147483647
      return seed % below
    }
    for (let turn = 0; turn < 40; turn++) {
      const routes = Array.from({ length: random(6) }, (_, index) =>
        kinds[kindNames[random(kindNames.length)]](`route-${index}`)
      )
      await next(routes)
      expect(expectCurrent().rows).toHaveLength(routes.length)
    }
  })
})

describe("the header", () => {
  const count = (kind: Kind, amount: number) =>
    Array.from({ length: amount }, (_, index) => kinds[kind](`${kind} ${index}`))

  test.each<[string, string, FakeRoute[]]>([
    [
      "2 of 6 routes are turning requests away",
      "2 of 6 routes were turning requests away",
      mixed,
    ],
    [
      "1 of 6 routes is turning requests away",
      "1 of 6 routes was turning requests away",
      [...count("unhealthy", 1), ...count("forwarded", 5)],
    ],
    [
      "3 of 3 routes are turning requests away",
      "3 of 3 routes were turning requests away",
      [...count("unhealthy", 1), ...count("breaker open", 2)],
    ],
    [
      "No routes are turning requests away",
      "No routes were turning requests away",
      [...count("testing", 1), ...count("forwarded", 5)],
    ],
    [
      "No routes are turning requests away",
      "No routes were turning requests away",
      count("ready to test", 2),
    ],
    [
      "No routes are turning requests away",
      "No routes were turning requests away",
      count("testing", 1),
    ],
    [
      "All 6 routes are forwarding requests",
      "All 6 routes were forwarding requests",
      [
        ...count("forwarded", 4),
        ...count("forwarded without a target", 1),
        ...count("forwarded with unknown health", 1),
      ],
    ],
  ])("says %j and, when old, %j", async (now, before, routes) => {
    await openGate(routes)
    expect(expectCurrent().summary).toBe(now)

    await hideTab()
    expect(expectOld().summary).toBe(before)
  })

  test.each(["unhealthy", "forwarded"] as const)(
    "is right for a single route that is %s",
    async (kind) => {
      await openGate(count(kind, 1))
      expect(expectCurrent().rows).toHaveLength(1)
    }
  )

  test("is no error without any routes", async () => {
    await openGate([])
    expect(readGate()).toMatchObject({ unreachable: false, rows: [] })
  })
})
