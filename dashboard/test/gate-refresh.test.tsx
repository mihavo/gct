import { cleanup } from "@testing-library/react"
import { beforeEach, describe, expect, test, vi } from "vitest"
import { advance, hideTab, holdAnswers, openPage, showTab } from "./dashboard"
import {
  expectCurrent,
  expectLoading,
  expectNoRows,
  expectOld,
  expectUnreachableWithRows,
  failure,
  gateReply,
  kinds,
  mixed,
  never,
  openGate,
  readGate,
  route,
  row,
} from "./gate"
import { setTimeZone } from "./reading"

beforeEach(() => setTimeZone("UTC"))

const forever = 3_600_000

const numbered = (number: number) =>
  gateReply([
    route("orders", { breaker: { state: "closed", failed_in_a_row: number } }),
  ])

function shownNumber() {
  return Number(/, (\d+) of/.exec(readGate().rows[0].breaker)![1])
}

function openHeld(first?: Response) {
  const held = holdAnswers()
  let given = first
  const ask = () => {
    if (given) {
      const answer = given
      given = undefined
      return answer
    }
    return held.program(new Request("http://gate.test"))
  }
  return openGate(ask).then((page) => ({ ...page, requests: held.requests }))
}

describe("the Gate page", () => {
  test("asks the gate for /routes at once and every two seconds", async () => {
    const { asked } = await openGate()
    expect(asked.map(({ method, url }) => [method, new URL(url).pathname])).toEqual(
      [["GET", "/routes"]]
    )
    await advance(1999)
    expect(asked).toHaveLength(1)
    await advance(1)
    expect(asked).toHaveLength(2)
    await advance(60_000)
    expect(asked).toHaveLength(32)
    expectCurrent()
  })

  test("says that it's loading until the first answer or five seconds", async () => {
    const page = await openGate(mixed, { serverDelay: forever })
    expectLoading()
    await advance(4999)
    expectLoading()
    await advance(1)
    expectNoRows()

    page.slowServerBy(0)
    await advance(1000)
    expectCurrent()
  })

  test("shows the first answer as soon as it is there", async () => {
    const { requests } = await openHeld()
    expectLoading()
    requests[0].resolve(gateReply())
    await advance(0)
    expectCurrent()
  })

  test("says that the gate can't be reached when the dashboard's server is gone", async () => {
    const page = await openGate()
    page.stopServer()
    await advance(2000)
    expectUnreachableWithRows()

    page.startServer()
    await advance(2000)
    expectCurrent()
  })

  test("goes from no gate to one that is back", async () => {
    const { next } = await openGate(failure)
    expectNoRows()
    await advance(60_000)
    expectNoRows()
    await next(mixed)
    expectCurrent()
  })

  test("says that it got no answer until there was a valid one", async () => {
    const { next } = await openGate(failure)
    expectNoRows()
    await next(() => gateReply([], { checker: "gone" }))
    expectNoRows()
    await next([])
    expectCurrent()
    await next(failure)
    expectNoRows("14:02:19")
  })

  test("doesn't let one failure and an answer mix", async () => {
    const { next } = await openGate(mixed)
    for (let time = 0; time < 4; time++) {
      await next(failure)
      expectUnreachableWithRows()
      await next(mixed)
      expectCurrent()
    }
  })
})

describe("an answer without routes", () => {
  const empty = (now = "2026-12-29T14:02:19Z") => () => gateReply([], { now })

  test("is current like any other", async () => {
    await openGate(empty())
    expect(expectCurrent()).toMatchObject({ rows: [], updated: "now" })
    await advance(1000)
    expect(expectCurrent().updated).toBe("1s ago")
  })

  test("keeps its time through one failure and many", async () => {
    const { next } = await openGate(empty())
    for (const answer of [failure, () => gateReply("none"), failure, failure]) {
      await next(answer)
      expectNoRows("14:02:19")
    }
    await advance(forever)
    expectNoRows("14:02:19")
  })

  test("keeps the time of the latest one", async () => {
    const { next } = await openGate(mixed)
    await next(empty("2026-12-29T14:02:21Z"))
    await next(empty("2026-12-29T14:02:23Z"))
    await next(failure)
    expectNoRows("14:02:23")
  })

  test("keeps its time in the browser's time zone", async () => {
    setTimeZone("Asia/Kolkata")
    const { next } = await openGate(empty())
    vi.setSystemTime("1970-01-01")
    await next(failure)
    expectNoRows("19:32:19")
  })

  test("keeps its time when the next one takes too long", async () => {
    const page = await openGate(empty())
    page.slowServerBy(forever)
    await advance(6999)
    expect(expectCurrent().unreachable).toBe(false)
    await advance(1)
    expectNoRows("14:02:19")
  })

  test.each(["the tab was hidden", "another page was open"])(
    "keeps its time after %s",
    async (how) => {
      const leave = () =>
        how === "the tab was hidden" ? hideTab() : openPage("Checker")
      const comeBack = () =>
        how === "the tab was hidden" ? showTab() : openPage("Gate")
      const page = await openGate(empty())
      page.prepare(never)
      await leave()
      await advance(10_000)
      await comeBack()
      expectLoading()
      await advance(5000)
      expectNoRows("14:02:19")

      await leave()
      await advance(10_000)
      await comeBack()
      expectNoRows("14:02:19")
      page.prepare(empty("2026-12-29T14:03:00Z"))
      await advance(2000)
      expect(expectCurrent().rows).toEqual([])
    }
  )

  test("gives way to one with routes, whose time and rows then stay", async () => {
    const { next } = await openGate(empty())
    await next(failure)
    await next(() => gateReply(mixed, { now: "2026-12-29T14:02:23Z" }))
    expect(expectCurrent().updated).toBe("now")
    await next(failure)
    expect(expectUnreachableWithRows()).toMatchObject({
      lastAnswerAt: "14:02:23",
      selected: "auth",
    })
  })
})

describe("the five seconds without an answer", () => {
  test("make the rows old on time", async () => {
    const page = await openGate()
    page.slowServerBy(forever)
    await advance(6999)
    expectCurrent()
    await advance(1)
    expectUnreachableWithRows()
  })

  test("still count an answer after 4999 milliseconds, but none after 5001", async () => {
    const page = await openGate(mixed, { serverDelay: 4999 })
    await advance(4999)
    for (let time = 0; time < 10; time++) {
      expectCurrent()
      await advance(700)
    }
    page.slowServerBy(5001)
    await advance(8000)
    for (let time = 0; time < 10; time++) {
      expectUnreachableWithRows()
      await advance(700)
    }
  })

  test("end each request, so that they don't pile up", async () => {
    const page = await openGate(mixed, { serverDelay: forever })
    for (let time = 0; time < 20; time++) {
      expect(page.openRequests()).toBeLessThanOrEqual(3)
      await advance(1000)
    }
  })
})

describe("answers that overlap", () => {
  const orders = [
    [1, 2, 3],
    [1, 3, 2],
    [2, 1, 3],
    [2, 3, 1],
    [3, 1, 2],
    [3, 2, 1],
  ]
  const outcomes = [
    [true, true, true],
    [false, true, true],
    [true, false, true],
    [true, true, false],
    [false, false, true],
    [true, false, false],
  ]

  test.each(
    orders.flatMap((order) => outcomes.map((good) => ({ order, good })))
  )(
    "never let an earlier one replace a later one: $order, good: $good",
    async ({ order, good }) => {
      const { requests } = await openHeld(numbered(9))
      await advance(2000)
      await advance(2000)
      await advance(2000)
      expect(requests).toHaveLength(3)
      expect(shownNumber()).toBe(9)

      let latest = 0
      let shown = 9
      for (const turn of order) {
        requests[turn - 1].resolve(good[turn - 1] ? numbered(turn) : failure())
        await advance(0)
        if (turn > latest) {
          latest = turn
          shown = good[turn - 1] ? turn : shown
        }
        expect(shownNumber()).toBe(shown)
        if (good[latest - 1]) {
          expectCurrent()
        } else {
          expectUnreachableWithRows()
        }
      }
    }
  )

  test("are all shown in turn when each takes 4.9 seconds", async () => {
    let asked = 0
    await openGate(async () => {
      const number = ++asked
      await new Promise((resolve) => setTimeout(resolve, 4900))
      return numbered(number)
    })
    await advance(4900)
    for (let number = 1; number < 7; number++) {
      expectCurrent()
      expect(shownNumber()).toBe(number)
      await advance(2000)
    }
  })

  test("aren't blocked by one that hangs", async () => {
    let asked = 0
    await openGate(() => (++asked === 2 ? never() : numbered(asked)))
    for (let time = 0; time < 12; time++) {
      expectCurrent()
      await advance(1000)
    }
    expect(shownNumber()).toBe(7)
  })
})

describe("the time in the header", () => {
  test("counts from the arrival of the answer until the next one", async () => {
    const { requests } = await openHeld(gateReply())
    for (const updated of ["now", "1s ago", "2s ago", "3s ago", "4s ago"]) {
      expect(expectCurrent().updated).toBe(updated)
      await advance(1000)
    }
    requests[0].resolve(gateReply())
    await advance(0)
    expect(expectCurrent().updated).toBe("now")
  })

  test.each(["1970-01-01", "2099-01-01"])(
    "isn't changed by a browser clock at %s",
    async (time) => {
      await openHeld(gateReply())
      vi.setSystemTime(time)
      await advance(1000)
      expect(expectCurrent().updated).toBe("1s ago")
      await hideTab()
      expect(expectOld().lastAnswerAt).toBe("14:02:19")
    }
  )

  test.each([
    ["UTC", "14:02:19"],
    ["Asia/Kolkata", "19:32:19"],
    ["America/New_York", "09:02:19"],
  ])("is the gate's own one in %s when the data is old", async (zone, time) => {
    setTimeZone(zone)
    const { next } = await openGate()
    await next(failure)
    expect(expectOld().lastAnswerAt).toBe(time)
  })

  test("is the one of the last good answer", async () => {
    const { next } = await openGate()
    await next(() => gateReply(mixed, { now: "2026-12-29T14:02:21Z" }))
    await next(failure)
    await next(() => gateReply(mixed, { now: "later" }))
    expect(expectOld().lastAnswerAt).toBe("14:02:21")
  })

  test("is right again at once after an hour without an answer", async () => {
    const { next } = await openGate()
    await next(failure)
    await advance(forever)
    await next(mixed)
    expect(expectCurrent().updated).toBe("now")
    await advance(1000)
    expect(expectCurrent().updated).toBe("1s ago")
  })
})

describe("a hidden tab", () => {
  type Page = Awaited<ReturnType<typeof openGate>>

  const before: Record<string, () => Promise<Page>> = {
    "before the first answer": () => openGate(never),
    "with current rows": () => openGate(),
    "with a request open": async () => {
      const page = await openGate()
      page.prepare(never)
      await advance(2500)
      expect(page.openRequests()).toBe(1)
      return page
    },
    "with rows and no gate": async () => {
      const page = await openGate()
      await page.next(failure)
      expectUnreachableWithRows()
      return page
    },
    "without rows and no gate": () => openGate(failure),
    "without routes": () => openGate([]),
    "opened hidden": async () => {
      await hideTab()
      const page = await openGate()
      expect(page.asked).toEqual([])
      return page
    },
  }

  test.each(Object.entries(before))(
    "%s asks for nothing, then once when shown and every two seconds after",
    async (_, open) => {
      const { asked, prepare, openRequests } = await open()
      await hideTab()
      await advance(0)
      expect(openRequests()).toBe(0)
      asked.length = 0
      await advance(60_000)
      expect(asked).toEqual([])
      expect(vi.getTimerCount()).toBe(0)

      prepare(mixed)
      await showTab()
      expect(asked).toHaveLength(1)
      await advance(0)
      expectCurrent()
      await advance(1999)
      expect(asked).toHaveLength(1)
      await advance(1)
      expect(asked).toHaveLength(2)
      await advance(18_000)
      expect(asked).toHaveLength(11)
      expectCurrent()
    }
  )

  test("never asks twice as often after it was hidden again and again", async () => {
    const { asked } = await openGate()
    for (let time = 0; time < 3; time++) {
      await hideTab()
      await hideTab()
      await showTab()
      await showTab()
    }
    asked.length = 0
    await advance(20_000)
    expect(asked).toHaveLength(10)
  })

  test("has its rows marked as old before it is shown again", async () => {
    const page = await openGate()
    await hideTab()
    expect(expectOld().unreachable).toBe(false)

    page.prepare(never)
    await showTab()
    await advance(4999)
    expect(expectOld().unreachable).toBe(false)
    await advance(1)
    expectUnreachableWithRows()
  })

  test("ignores an answer to a request from before", async () => {
    const { requests } = await openHeld(numbered(1))
    await advance(2000)
    await hideTab()
    requests[0].resolve(numbered(2))
    await advance(0)
    expect(expectOld().unreachable).toBe(false)
    await showTab()
    expect(shownNumber()).toBe(1)
    expectOld()

    requests[1].resolve(numbered(3))
    await advance(0)
    expectCurrent()
    expect(shownNumber()).toBe(3)
  })

  test("keeps saying that the gate can't be reached until an answer comes", async () => {
    const page = await openGate()
    await page.next(failure)
    page.prepare(never)
    await hideTab()
    await showTab()
    expectUnreachableWithRows()
  })

  test("keeps the selection and the focus", async () => {
    await openGate()
    row("search").click()
    await advance(0)
    await hideTab()
    await advance(10_000)
    await showTab()
    await advance(0)
    expect(expectCurrent().selected).toBe("search")
    expect(document.activeElement).toBe(row("search"))
  })
})

describe("nothing", () => {
  test("is left behind when the dashboard is gone", async () => {
    const page = await openGate()
    page.prepare(never)
    await advance(4000)
    cleanup()
    await advance(0)
    expect(page.openRequests()).toBe(0)
    page.asked.length = 0
    await advance(60_000)
    expect(page.asked).toEqual([])
    expect(vi.getTimerCount()).toBe(0)
  })

  test("is asked for while another page is open", async () => {
    const page = await openGate()
    page.prepare(never)
    await advance(4000)
    expect(page.openRequests()).toBe(2)
    await openPage("Checker")
    page.asked.length = 0
    await hideTab()
    await advance(0)
    expect(page.openRequests()).toBe(0)
    await advance(10_000)
    expect(vi.getTimerCount()).toBe(0)
    await showTab()
    await advance(60_000)
    expect(page.asked).toEqual([])
  })

  test("looks current when the page is opened again", async () => {
    const page = await openGate([kinds.unhealthy("orders")])
    await openPage("Checker")
    await advance(forever)
    page.prepare(never)
    await openPage("Gate")
    expect(expectOld().unreachable).toBe(false)
    await advance(5000)
    expectUnreachableWithRows()
    await page.next([kinds.forwarded("orders")])
    expect(expectCurrent().updated).toBe("now")
  })

  test("is asked for when the page is opened again in a hidden tab", async () => {
    const page = await openGate()
    await openPage("Checker")
    page.asked.length = 0
    await hideTab()
    await openPage("Gate")
    await advance(10_000)
    expect(page.asked).toEqual([])
    expectOld()
    await showTab()
    await advance(0)
    expect(page.asked).toHaveLength(1)
    expectCurrent()
  })
})
