import { fireEvent, screen, within } from "@testing-library/react"
import { beforeEach, describe, expect, test } from "vitest"
import {
  advance,
  goBack,
  hideTab,
  openDashboardAt,
  openPage,
  showTab,
} from "./dashboard"
import { failure, gateReply } from "./gate"
import {
  card,
  dayAgo,
  goodDays,
  historyOf,
  historyWith,
  minute,
  rowNames,
  strip,
  unhealthyOn,
  uptime,
  valueText,
  wholeDay,
} from "./history"
import {
  answerWith,
  billing,
  filterButtons,
  orders,
  readPage,
  reply,
  search,
  setTimeZone,
  type Row,
} from "./reading"

const address = "/checker?view=history"
const barInPath = /M([\d.]+) ([\d.]+)h[\d.]+v([\d.]+)h/g
const until = "Until Dec 28, 14:02:09 UTC"

beforeEach(() => setTimeZone("America/Los_Angeles"))

type Answer = () => Response | Promise<Response>

async function open(history: unknown = historyWith(), at = address) {
  const answers: Record<"targets" | "history" | "routes", Answer> = {
    targets: () => reply(),
    history: giving(history),
    routes: () => gateReply(),
  }
  const asked = { targets: 0, history: 0, routes: 0 }
  const ask = (request: Request) => {
    const kind = new URL(request.url).pathname.slice(1) as keyof typeof answers
    asked[kind]++
    return answers[kind]()
  }
  await openDashboardAt(at, { checker: ask, gate: ask })
  return { answers, asked }
}

async function pass(milliseconds: number) {
  for (let left = milliseconds; left > 1000; left -= 1000) {
    await advance(1000)
  }
  await advance(milliseconds % 1000 || Math.min(milliseconds, 1000))
}

function giving(history: unknown): Answer {
  return () =>
    typeof history === "string"
      ? new Response(history)
      : Response.json(history)
}

function after(milliseconds: number, answer: Answer): Answer {
  return async () => {
    await new Promise((resolve) => setTimeout(resolve, milliseconds))
    return answer()
  }
}

function ordersWith(changes: object, more: object = {}) {
  return historyWith({
    targets: [
      historyOf("orders", changes),
      historyOf("billing"),
      historyOf("search"),
    ],
    ...more,
  })
}

const badOrders = ordersWith({ days: unhealthyOn({ 1: wholeDay }) })

function press(name: string, ...keys: string[]) {
  keys.forEach((key) => fireEvent.keyDown(strip(name), { key }))
}

function goToDay(name: string, daysAgo: number) {
  press(name, "End", ...Array<string>(daysAgo).fill("ArrowLeft"))
}

function click(name: string) {
  fireEvent.click(screen.getByRole("button", { name }))
}

function mainText() {
  return screen.getByRole("main").textContent
}

type Shape = [top: number, height: number]

function silhouette(shapes: Shape[]) {
  const spans: [number, number][] = []
  for (const [top, height] of shapes.toSorted((a, b) => a[0] - b[0])) {
    const last = spans.at(-1)
    if (last && top <= last[1]) {
      last[1] = Math.max(last[1], top + height)
    } else {
      spans.push([top, top + height])
    }
  }
  return JSON.stringify(spans)
}

function legend() {
  const line = screen.getByText("Days and times are in UTC").parentElement!
  return Array.from(line.querySelectorAll("svg"), (svg) => ({
    words: svg.parentElement!.textContent!,
    shape: silhouette(
      Array.from(svg.querySelectorAll("rect"), (rect) => [
        Number(rect.getAttribute("y")),
        Number(rect.getAttribute("height")),
      ])
    ),
  }))
}

function barsOf(name: string) {
  const svg = strip(name).querySelector("svg")!
  const width = Number(svg.getAttribute("viewBox")!.split(" ")[2])
  const days = Array.from({ length: width / 10 }, (): Shape[] => [])
  for (const path of svg.querySelectorAll("path")) {
    const drawn = path.getAttribute("d")!
    for (const [, left, top, height] of drawn.matchAll(barInPath)) {
      days[Math.floor(Number(left) / 10)].push([Number(top), Number(height)])
    }
  }
  const words = new Map(legend().map(({ words, shape }) => [shape, words]))
  return days.map((shapes) => words.get(silhouette(shapes)))
}

describe("uptime", () => {
  test.each([
    ["one unhealthy millisecond in 90 days", unhealthyOn({ 45: 1 }), "99.99%"],
    [
      "one healthy millisecond in 90 days",
      goodDays().map(({ day }, index) => ({
        day,
        healthy_ms: index === 0 ? 1 : 0,
        unhealthy_ms: wholeDay,
      })),
      "0.00%",
    ],
    [
      "three known milliseconds",
      [{ day: dayAgo(0), healthy_ms: 2, unhealthy_ms: 1 }],
      "66.66%",
    ],
  ])("is exact for %s", async (_, days, shown) => {
    await open(ordersWith({ days }))
    expect(uptime("orders")).toBe(shown)
    expect(valueText("orders")).toContain(`Last 90 days, ${shown} uptime`)
  })

  test("counts only the days that are shown and kept", async () => {
    const bad = [-1, 70, 90, 400].map((days) => ({
      day: dayAgo(days),
      healthy_ms: 0,
      unhealthy_ms: wholeDay,
    }))
    const days = [...bad, ...goodDays(69)].toReversed()
    await open(ordersWith({ days }, { kept_from: `${dayAgo(69)}T00:00:00Z` }))
    expect(valueText("orders")).toBe(
      "Last 90 days, 100% uptime, no data on 20 days"
    )
    expect(uptime("orders")).toBe("100%")
  })
})

describe("the bars", () => {
  test("have six kinds that differ without their color", async () => {
    await open()
    const shapes = legend()
    expect(shapes.map(({ words }) => words)).toEqual([
      "healthy",
      "unhealthy under 30m",
      "under 2h",
      "2h or more",
      "checker not running",
      "no data",
    ])
    expect(new Set(shapes.map(({ shape }) => shape)).size).toBe(6)
  })

  test("change at exactly 30 minutes and 2 hours", async () => {
    const days = unhealthyOn({
      6: 1,
      5: 30 * minute - 1,
      4: 30 * minute,
      3: 120 * minute - 1,
      2: 120 * minute,
      1: wholeDay,
    })
    await open(ordersWith({ days }))
    expect(barsOf("orders").slice(-8)).toEqual([
      "healthy",
      "unhealthy under 30m",
      "unhealthy under 30m",
      "under 2h",
      "under 2h",
      "2h or more",
      "2h or more",
      "healthy",
    ])
    expect(barsOf("billing")).toEqual(Array(90).fill("healthy"))
  })

  test("know on which days the checker ran, to the millisecond", async () => {
    const running = [
      [`${dayAgo(6)}T22:00:00Z`, `${dayAgo(5)}T00:00:00Z`],
      [`${dayAgo(3)}T00:00:00Z`, `${dayAgo(3)}T00:00:00.001Z`],
      [`${dayAgo(1)}T23:59:59.999Z`, `${dayAgo(0)}T00:00:00Z`],
    ].map(([from, to]) => ({ from, to }))
    await open(ordersWith({ days: [] }, { running }))
    expect(barsOf("orders").slice(-8)).toEqual([
      "checker not running",
      "no data",
      "checker not running",
      "checker not running",
      "no data",
      "checker not running",
      "no data",
      "no data",
    ])
  })

  test("are right for a checker that ran never or thousands of times", async () => {
    const { answers } = await open(ordersWith({ days: [] }, { running: [] }))
    expect(uptime("orders")).toBe("No data")
    expect(valueText("orders")).toBe(
      "Last 90 days, no uptime, checker not running on 89 days, no data on 1 day"
    )

    const running = Array.from({ length: 45 * 200 }, (_, index) => {
      const day = dayAgo(89 - 2 * Math.floor(index / 200))
      const from = Date.parse(day) + (index % 200) * 7 * minute
      return {
        from: new Date(from).toISOString(),
        to: new Date(from + minute).toISOString(),
      }
    })
    answers.history = giving(ordersWith({ days: [] }, { running }))
    await pass(60_000)
    expect(valueText("orders")).toBe(
      "Last 90 days, no uptime, checker not running on 44 days, no data on 46 days"
    )
  })
})

describe("the day that is shown", () => {
  test("is always the one that a screen reader gets", async () => {
    await open()
    const dates: string[] = []
    press("orders", "Home", "ArrowLeft")
    for (let day = 1; day <= 90; day++) {
      const date = card()!.querySelector("strong")!.textContent!
      dates.push(date)
      expect(valueText("orders")).toBe(`${date}, 100% uptime`)
      expect(strip("orders").getAttribute("aria-valuenow")).toBe(String(day))
      press("orders", "ArrowRight")
    }
    expect(new Set(dates).size).toBe(90)
    expect([dates[0], dates[89]]).toEqual(["Wed, Sep 30", "Today"])
    expect(valueText("orders")).toBe("Today, 100% uptime")
  })

  test("stays the same in a new period, unless it isn't in it", async () => {
    await open()
    goToDay("orders", 10)
    click("30 days")
    expect(valueText("orders")).toBe("Fri, Dec 18, 100% uptime")
    expect(strip("orders").getAttribute("aria-valuenow")).toBe("20")
    expect(strip("orders").getAttribute("aria-valuemax")).toBe("30")
    expect(barsOf("orders")).toHaveLength(30)

    click("90 days")
    goToDay("orders", 30)
    click("30 days")
    expect(card()).toBeNull()
    expect(valueText("orders")).toBe("Last 30 days, 100% uptime")
  })

  test("stays the same when midnight UTC passes", async () => {
    const { answers } = await open()
    const days = [
      ...goodDays().slice(0, -1),
      { day: dayAgo(0), healthy_ms: wholeDay, unhealthy_ms: 0 },
      { day: dayAgo(-1), healthy_ms: 9000, unhealthy_ms: 0 },
    ]
    const tomorrow = historyWith({
      now: `${dayAgo(-1)}T00:00:09Z`,
      kept_from: `${dayAgo(88)}T00:00:00Z`,
      targets: ["orders", "billing"].map((name) => historyOf(name, { days })),
    })
    press("orders", "End")
    expect(valueText("orders")).toBe("Today, 100% uptime")

    answers.history = giving(tomorrow)
    await pass(60_000)
    expect(valueText("orders")).toBe("Mon, Dec 28, 100% uptime")
    expect(card()!.textContent).toBe("Mon, Dec 28100% uptime")
    expect(strip("orders").getAttribute("aria-valuenow")).toBe("89")
    press("orders", "ArrowRight")
    expect(valueText("orders")).toBe("Today, 100% uptime")

    answers.history = giving(historyWith())
    await pass(60_000)
    press("orders", "Home")
    expect(valueText("orders")).toBe("Wed, Sep 30, 100% uptime")
    answers.history = giving(tomorrow)
    await pass(60_000)
    expect(card()).toBeNull()
  })
})

describe("the outages of a day", () => {
  const unhealthyDays = unhealthyOn({
    0: minute,
    1: minute,
    2: minute,
    3: minute,
    4: minute,
  })

  function outagesOnDay(daysAgo: number) {
    goToDay("orders", daysAgo)
    return Array.from(card()!.querySelectorAll("li"), (row) =>
      Array.from(row.children, (part) => part.textContent).join(" ")
    )
  }

  test("have one of several days on each of them", async () => {
    const from = `${dayAgo(4)}T23:00:00Z`
    const to = `${dayAgo(1)}T01:00:00Z`
    const outages = [{ from, to, result: "FAIL" }]
    await open(ordersWith({ days: unhealthyDays, outages }))
    expect([5, 4, 3, 2, 1, 0].map(outagesOnDay)).toEqual([
      [],
      ["23:00 to Dec 27, 01:00 FAIL 2d 2h"],
      ["Dec 24, 23:00 to Dec 27, 01:00 FAIL 2d 2h"],
      ["Dec 24, 23:00 to Dec 27, 01:00 FAIL 2d 2h"],
      ["Dec 24, 23:00 to 01:00 FAIL 2d 2h"],
      [],
    ])
  })

  test("have one that goes on since an earlier day until today", async () => {
    const outages = [{ from: `${dayAgo(2)}T23:00:00Z`, result: "TIMEOUT" }]
    await open(ordersWith({ days: unhealthyDays, outages }))
    expect([3, 2, 1, 0].map(outagesOnDay)).toEqual([
      [],
      ["since 23:00 TIMEOUT 1d 15h"],
      ["since Dec 26, 23:00 TIMEOUT 1d 15h"],
      ["since Dec 26, 23:00 TIMEOUT 1d 15h"],
    ])
  })

  test("leave out one that only touches the day at midnight", async () => {
    const outages = [
      { from: `${dayAgo(3)}T22:00:00Z`, to: `${dayAgo(2)}T00:00:00Z` },
      { from: `${dayAgo(1)}T00:00:00Z`, to: `${dayAgo(1)}T00:30:00Z` },
    ].map((outage) => ({ ...outage, result: "FAIL" }))
    await open(ordersWith({ days: unhealthyDays, outages }))
    expect([3, 2, 1].map(outagesOnDay)).toEqual([
      ["22:00 to 24:00 FAIL 2h"],
      [],
      ["00:00 to 00:30 FAIL 30m"],
    ])
  })

  test("say that older ones were cut, until the day they are complete", async () => {
    const outages = Array.from({ length: 1000 }, (_, index) => {
      const from = Date.parse(`${dayAgo(2)}T12:00:00Z`) + index * 30_000
      return {
        from: new Date(from).toISOString(),
        to: new Date(from + 10_000).toISOString(),
        result: "FAIL",
      }
    })
    const note = "Outages before Dec 26, 12:00:00 may be missing"
    const cut = { days: unhealthyDays, outages }
    const { answers } = await open(
      ordersWith({ ...cut, complete_from: `${dayAgo(2)}T12:00:00Z` })
    )
    goToDay("orders", 2)
    expect(valueText("orders")).toMatch(
      new RegExp(`At least 996 more outages\\. ${note}$`)
    )
    goToDay("orders", 4)
    expect(valueText("orders")).toBe(
      `Thu, Dec 24, 99.93% uptime, unhealthy for 1m. ${note}`
    )

    answers.history = giving(
      ordersWith({ ...cut, complete_from: `${dayAgo(2)}T00:00:00Z` })
    )
    await pass(60_000)
    expect(valueText("orders")).toContain("may be missing")
    goToDay("orders", 2)
    expect(valueText("orders")).toMatch(/\. 996 more outages$/)
  })

  test("aren't shown on a day before the kept ones", async () => {
    await open(
      ordersWith(
        {
          complete_from: `${dayAgo(29)}T00:00:00Z`,
          days: goodDays(29),
          outages: [
            {
              from: `${dayAgo(32)}T23:50:00Z`,
              to: `${dayAgo(29)}T00:10:00Z`,
              result: "FAIL",
            },
          ],
        },
        { kept_from: `${dayAgo(29)}T00:00:00Z` }
      )
    )
    goToDay("orders", 30)
    expect(card()!.querySelectorAll("li")).toHaveLength(0)
    expect(valueText("orders")).toBe("Sat, Nov 28, No data")
    expect(outagesOnDay(29)).toEqual(["Nov 26, 23:50 to 00:10 FAIL 2d"])
  })
})

describe("an answer that doesn't fit", () => {
  const period = { from: "2026-12-27T01:00:00Z", to: "2026-12-27T02:00:00Z" }
  const total = { day: dayAgo(1), healthy_ms: 1, unhealthy_ms: 0 }

  const wrong: Record<string, unknown> = {
    nothing: null,
    "a list": [],
    "the answer for the targets": answerWith(),
    "no available": historyWith({ available: undefined }),
    "available as a text": historyWith({ available: "true" }),
    "no now": historyWith({ now: undefined }),
    "a now that isn't in UTC": historyWith({
      now: "2026-12-28T14:02:09+02:00",
    }),
    "no now and not available": { available: false },
    "no kept_from": historyWith({ kept_from: undefined }),
    "running as null": historyWith({ running: null }),
    "running without an end": historyWith({ running: [{ from: period.from }] }),
    "targets by name": historyWith({
      targets: { orders: historyOf("orders") },
    }),
    "a target that is null": historyWith({ targets: [null] }),
    "a target without a name": ordersWith({ name: undefined }),
    "no complete_from": ordersWith({ complete_from: undefined }),
    "days as null": ordersWith({ days: null }),
    "a day in month 13": ordersWith({
      days: [{ ...total, day: "2026-13-01" }],
    }),
    "a day that doesn't exist": ordersWith({
      days: [{ ...total, day: "2026-11-31" }],
    }),
    "more healthy time than a day has": ordersWith({
      days: [{ ...total, healthy_ms: wholeDay + 1 }],
    }),
    "more unhealthy time than a day has": ordersWith({
      days: [{ ...total, unhealthy_ms: wholeDay + 1 }],
    }),
    "a day with a time": ordersWith({ days: [{ ...total, day: period.from }] }),
    "a negative time": ordersWith({ days: [{ ...total, unhealthy_ms: -1 }] }),
    "a time as a text": ordersWith({ days: [{ ...total, healthy_ms: "1" }] }),
    "no unhealthy time": ordersWith({
      days: [{ ...total, unhealthy_ms: undefined }],
    }),
    "an outage without a result": ordersWith({ outages: [period] }),
    "an outage without a start": ordersWith({
      outages: [{ to: period.to, result: "FAIL" }],
    }),
    "an outage that ends at no time": ordersWith({
      outages: [{ ...period, to: "soon", result: "FAIL" }],
    }),
    "no no_data": ordersWith({ no_data: undefined }),
  }

  test.each(Object.entries(wrong))(
    "with %s is a failure and never shown",
    async (_, answer) => {
      const { answers } = await open(answer)
      expect(screen.getByRole("status").textContent).toContain(
        "Can't read the history"
      )
      expect(mainText()).not.toMatch(/no data|uptime/i)

      answers.history = giving(badOrders)
      await pass(60_000)
      expect(mainText()).not.toContain("Until")
      answers.history = giving(answer)
      await pass(60_000)
      expect(screen.getByRole("alert").textContent).toContain(
        "Can't read the history"
      )
      expect(mainText()).toContain(until)
      expect(uptime("orders")).toBe("98.88%")
    }
  )

  test.each([
    ["1e999", "0"],
    ["1e305", "5"],
    ["1e17", "1"],
  ])(
    "with %s healthy and %s unhealthy milliseconds has no wrong uptime",
    async (healthy, unhealthy) => {
      const days = [{ day: dayAgo(1), healthy_ms: 11111, unhealthy_ms: 22222 }]
      await open(
        JSON.stringify(ordersWith({ days }))
          .replace("11111", healthy)
          .replace("22222", unhealthy)
      )
      expect(mainText()).not.toMatch(/NaN|Infinity/)
      if (unhealthy !== "0" && screen.queryAllByRole("slider").length > 0) {
        expect(uptime("orders")).not.toBe("100%")
      }
    }
  )

  test("because a day doesn't exist isn't shown as another one", async () => {
    const days = [
      ...unhealthyOn({ 27: wholeDay }),
      { day: "2026-11-31", healthy_ms: wholeDay, unhealthy_ms: 0 },
    ]
    await open(ordersWith({ days }))
    if (screen.queryAllByRole("slider").length > 0) {
      expect(uptime("orders")).toBe("98.88%")
    }
  })
})

describe("the states", () => {
  test("go from bars to not available, to a failure and back", async () => {
    const { answers } = await open()
    const unavailable = giving({
      now: "2026-12-28T14:03:09Z",
      available: false,
    })
    const status = () => screen.getByRole("status").textContent
    answers.history = unavailable
    await pass(60_000)
    expect(status()).toBe(
      "The history isn't availableThe checker can't use its history file right now"
    )
    expect(mainText()).not.toMatch(/no data|uptime|until/i)

    answers.history = failure
    await pass(60_000)
    expect(status()).toBe(
      "Can't read the historyThe page tries again every minute"
    )
    expect(screen.queryByRole("alert")).toBeNull()

    answers.history = unavailable
    await pass(60_000)
    expect(status()).toContain("The history isn't available")
    answers.history = giving(historyWith())
    await pass(60_000)
    expect(rowNames()).toHaveLength(3)
    expect(mainText()).not.toContain("Until")
  })

  test("mark new history as old while the results are stale", async () => {
    const outages = [{ from: "2026-12-28T13:47:08Z", result: "FAIL" }]
    const { answers } = await open(
      ordersWith({ days: unhealthyOn({ 0: 15 * minute }), outages })
    )
    const strips = () =>
      screen.getAllByRole("alert").map(({ textContent }) => textContent)
    const stale = ["No new results since Dec 28, 14:02:07 UTC"]
    answers.targets = () => reply({ stale: true })
    await pass(2000)
    expect(strips()).toEqual(stale)
    expect(mainText()).toContain(until)
    press("orders", "End")
    expect(valueText("orders")).toMatch(
      /^Mon, Dec 28, .* from 13:47, FAIL, at least 15m$/
    )

    answers.history = failure
    await pass(60_000)
    expect(strips()).toEqual(stale)
    expect(mainText()).toContain(until)
    expect(mainText()).not.toContain("Today")
  })

  test("say that there is no history when the checker was lost before it", async () => {
    const { answers } = await open(historyWith(), "/checker")
    answers.history = failure
    click("History")
    await pass(0)
    answers.targets = failure
    await pass(2000)
    expect(screen.getByRole("status").textContent).toBe("No history to show")
    expect(screen.getByRole("alert").textContent).toContain(
      "Can't reach the checker"
    )
  })

  test.each(["List", "Gate"])(
    "mark the last history as old after %s until the next answer",
    async (place) => {
      const { answers, asked } = await open()
      if (place === "List") {
        click("List")
      } else {
        await openPage("Gate")
      }
      await pass(600_000)
      expect(asked.history).toBe(1)

      answers.history = after(1000, giving(badOrders))
      if (place === "List") {
        click("History")
      } else {
        await goBack()
      }
      await pass(900)
      expect(mainText()).toContain(until)
      expect(mainText()).not.toContain("Today")
      await pass(200)
      expect(mainText()).not.toContain("Until")
      expect(uptime("orders")).toBe("98.88%")
      expect(asked.history).toBe(2)
    }
  )
})

describe("the history is asked for", () => {
  const healthyOrders = { ...orders, health: "healthy" }

  test("once when a return also brings a change of health", async () => {
    const { answers, asked } = await open()
    answers.targets = failure
    await pass(4000)
    expect(asked.history).toBe(1)
    answers.targets = () => reply({ targets: [healthyOrders, billing, search] })
    await pass(10_000)
    expect(asked.history).toBe(2)
  })

  test("once for each of several returns", async () => {
    const { answers, asked } = await open()
    const targets = answers.targets
    for (let returns = 1; returns <= 4; returns++) {
      answers.targets = failure
      await pass(4000)
      answers.targets = targets
      await pass(2000)
      expect(asked.history).toBe(1 + returns)
    }
    await pass(59_999)
    expect(asked.history).toBe(5)
    await pass(1)
    expect(asked.history).toBe(6)
  })

  test("for a health that changes with every answer, and all are shown", async () => {
    const { answers, asked } = await open()
    let turn = 0
    answers.targets = () =>
      reply({ targets: [++turn % 2 ? healthyOrders : orders, billing, search] })
    answers.history = () => {
      const days = unhealthyOn({ 1: asked.history * 0.01 * wholeDay })
      return after(3000, giving(ordersWith({ days: days.slice(-2, -1) })))()
    }
    await pass(5000)
    const shown: string[] = []
    for (let second = 0; second < 10; second += 2) {
      shown.push(uptime("orders"))
      await pass(2000)
    }
    expect(shown).toEqual(["98.00%", "97.00%", "96.00%", "95.00%", "94.00%"])
    expect(asked).toEqual({ targets: 8, history: 8, routes: 0 })
  })

  test("not for a new order, result or duration", async () => {
    const { answers, asked } = await open()
    answers.targets = () =>
      reply({
        targets: [
          search,
          { ...billing, duration_ms: 99 },
          {
            ...orders,
            result: "TIMEOUT",
            status: undefined,
            failed_in_a_row: 9,
          },
        ],
      })
    await pass(58_000)
    expect(asked.history).toBe(1)
  })

  test("again after the tab was hidden during a request", async () => {
    const { answers, asked } = await open()
    answers.history = after(3000, giving(badOrders))
    await pass(61_000)
    await hideTab()
    answers.history = after(4000, giving(historyWith()))
    await showTab()
    await pass(3999)
    expect(mainText()).toContain(until)
    expect(uptime("orders")).toBe("100%")
    expect(screen.queryByRole("alert")).toBeNull()
    await pass(1)
    expect(mainText()).not.toContain("Until")
    expect(asked.history).toBe(3)
  })

  test("past a request that hangs", async () => {
    const { answers, asked } = await open()
    answers.history = () => new Promise(() => {})
    await pass(60_000)
    answers.history = giving(badOrders)
    answers.targets = () => reply({ targets: [healthyOrders, billing, search] })
    await pass(2000)
    expect(uptime("orders")).toBe("98.88%")
    await pass(10_000)
    expect(mainText()).not.toContain("Until")
    expect(screen.queryByRole("alert")).toBeNull()
    expect(asked.history).toBe(3)
  })

  test.each([
    ["the list", "/checker", "targets"],
    ["the Gate page", "/gate", "routes"],
  ] as const)(
    "never by %s, which asks every two seconds through failures and returns",
    async (_, at, kind) => {
      const { answers, asked } = await open(historyWith(), at)
      const good = answers[kind]
      for (let round = 1; round <= 3; round++) {
        answers[kind] = failure
        await pass(4000)
        answers[kind] = good
        await pass(4000)
        expect(asked).toEqual({
          targets: 0,
          routes: 0,
          history: 0,
          [kind]: 1 + round * 4,
        })
      }
    }
  )
})

describe("the targets", () => {
  function targetNamed(name: string, health = "healthy"): Row {
    return { ...billing, name, health }
  }

  function nameOf(slider: HTMLElement) {
    return slider.getAttribute("aria-label")!.replace(/, history by day$/, "")
  }

  test("have their own uptime and days, whatever their name", async () => {
    const names = [
      "__proto__",
      "constructor",
      `a "quoted" \\ name's`,
      "<img src=x onerror=alert(1)>",
      "مرحبا \u202e abc",
      "two, history by day",
      "x".repeat(300),
    ]
    const { answers } = await open(historyWith(), "/checker")
    answers.targets = () =>
      reply({ targets: names.map((name) => targetNamed(name)) })
    answers.history = giving(
      historyWith({
        targets: names.map((name, index) =>
          historyOf(name, {
            days: [
              {
                day: dayAgo(1),
                healthy_ms: index + 1,
                unhealthy_ms: 99 - index,
              },
            ],
          })
        ),
      })
    )
    await pass(2000)
    click("History")
    await pass(0)

    const sliders = screen.getAllByRole("slider")
    expect(sliders.map(nameOf)).toEqual(names)
    sliders.forEach((slider, index) => {
      const row = slider.closest("li")!
      within(row).getByTitle(names[index], { normalizer: String })
      expect(row.textContent).toContain(`Uptime ${index + 1}.00%`)
      fireEvent.keyDown(slider, { key: "End" })
      fireEvent.keyDown(slider, { key: "ArrowLeft" })
      expect(slider.getAttribute("aria-valuetext")).toContain(
        `Sun, Dec 27, ${index + 1}.00% uptime`
      )
    })
    expect(screen.getByRole("main").querySelector("img")).toBeNull()
  })

  test("that the history doesn't have aren't said to have no data", async () => {
    const { answers } = await open(
      historyWith({
        targets: [historyOf("billing"), historyOf("gone", { days: [] })],
      })
    )
    const rows = screen.getAllByRole("listitem").map((row) => row.textContent)
    expect(rows).toEqual([
      expect.stringContaining("billing"),
      expect.stringMatching(/^orders.*History not loaded yet$/),
      expect.stringMatching(/^search.*History not loaded yet$/),
    ])
    expect(rows.join()).not.toMatch(/no data/i)
    expect(mainText()).not.toContain("gone")

    answers.history = giving(badOrders)
    await pass(60_000)
    expect(rowNames()).toEqual(["orders", "billing", "search"])
  })

  test("come and go while a card is open", async () => {
    const { answers } = await open()
    goToDay("orders", 1)
    answers.history = giving(
      historyWith({
        targets: ["api", "billing", "orders"].map((name) => historyOf(name)),
      })
    )
    answers.targets = () =>
      reply({ targets: [targetNamed("api"), orders, billing] })
    await pass(2000)
    expect(rowNames()).toEqual(["billing", "orders", "api"])
    expect(valueText("orders")).toBe("Sun, Dec 27, 100% uptime")

    answers.targets = () => reply({ targets: [targetNamed("api"), billing] })
    await pass(2000)
    expect(rowNames()).toEqual(["api", "billing"])
    expect(card()).toBeNull()
  })

  test("keep the focus when the order changes", async () => {
    const { answers } = await open()
    const focused = strip("search")
    focused.focus()
    answers.history = giving(
      historyWith({
        targets: [
          historyOf("orders"),
          historyOf("billing"),
          historyOf("search", { days: unhealthyOn({ 1: wholeDay }) }),
        ],
      })
    )
    await pass(60_000)
    expect(rowNames()).toEqual(["search", "billing", "orders"])
    expect(strip("search")).toBe(focused)
    expect(document.activeElement).toBe(focused)
  })

  test("give the focus to a neighbor when the filter drops one", async () => {
    const names = ["a", "b", "c"]
    const healthy = new Set<string>()
    const { answers } = await open(
      historyWith({ targets: names.map((name) => historyOf(name)) }),
      "/checker"
    )
    answers.targets = () =>
      reply({
        targets: names.map((name) =>
          targetNamed(name, healthy.has(name) ? "healthy" : "unhealthy")
        ),
      })
    await pass(2000)
    click("History")
    await pass(0)
    fireEvent.click(filterButtons()[1])
    strip("b").focus()
    goToDay("b", 1)

    healthy.add("b")
    await pass(2000)
    expect(rowNames()).toEqual(names)
    expect(valueText("b")).toBe("Sun, Dec 27, 100% uptime")
    press("b", "Escape")
    expect(rowNames()).toEqual(["a", "c"])
    expect(document.activeElement).toBe(strip("c"))

    healthy.add("c")
    await pass(2000)
    expect(document.activeElement).toBe(strip("a"))
    healthy.add("a")
    await pass(2000)
    expect(document.activeElement).toBe(
      screen.getByRole("button", { name: "Show all targets" })
    )
  })
})

describe("the keys", () => {
  test("do nothing with a modifier or when they have no meaning", async () => {
    await open()
    const ignored = [
      ...["altKey", "ctrlKey", "metaKey", "shiftKey"].flatMap((modifier) =>
        ["ArrowLeft", "Home", "Escape"].map((key) => ({
          key,
          [modifier]: true,
        }))
      ),
      ...["Tab", "Enter", " ", "ArrowUp", "PageDown", "a"].map((key) => ({
        key,
      })),
    ]
    const summary = valueText("orders")
    for (const keys of ignored) {
      expect(fireEvent.keyDown(strip("orders"), keys)).toBe(true)
      expect(valueText("orders")).toBe(summary)
    }
    goToDay("orders", 1)
    for (const keys of ignored) {
      expect(fireEvent.keyDown(strip("orders"), keys)).toBe(true)
      expect(valueText("orders")).toBe("Sun, Dec 27, 100% uptime")
    }
    expect(fireEvent.keyDown(strip("orders"), { key: "Home" })).toBe(false)
  })

  test.each(["ArrowLeft", "ArrowRight", "End"])(
    "start with today for %s, also after Escape",
    async (key) => {
      await open()
      press("orders", "Escape", key)
      expect(valueText("orders")).toBe("Today, 100% uptime")
      press("orders", "Home", "Escape", key)
      expect(valueText("orders")).toBe("Today, 100% uptime")
    }
  )
})

describe("the address", () => {
  test.each(["view=", "view=list", "view=History", "view=history2", "history"])(
    "with %s opens the list",
    async (query) => {
      const { asked } = await open(historyWith(), `/checker?${query}`)
      expect(rowNames()).toEqual([])
      expect(readPage().rows).toHaveLength(3)
      expect(asked.history).toBe(0)
    }
  )

  test("can name a target for the list as well, without a step", async () => {
    const { asked } = await open(historyWith(), `${address}&target=billing`)
    const steps = window.history.length
    expect(rowNames()).toHaveLength(3)
    click("List")
    await pass(0)
    expect(readPage().selected).toBe("billing")
    click("History")
    await pass(0)
    expect(window.location.search).toBe("?view=history")
    expect(window.history.length).toBe(steps)
    expect(asked.history).toBe(2)
  })

  test("brings back the view with its period and filter", async () => {
    await open()
    click("30 days")
    fireEvent.click(filterButtons()[1])
    await openPage("Gate")
    await goBack()
    expect(rowNames()).toEqual(["orders"])
    expect(barsOf("orders")).toHaveLength(30)
  })
})
