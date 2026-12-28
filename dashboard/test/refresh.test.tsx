import { beforeEach, describe, expect, test, vi } from "vitest"
import {
  advance,
  hideTab,
  holdAnswers,
  openDashboard,
  showTab,
} from "./dashboard"
import {
  billing,
  expectCurrent,
  expectOld,
  orders,
  readPage,
  reply,
  search,
  setTimeZone,
} from "./reading"

const failure = () => new Response("broke", { status: 500 })

beforeEach(() => setTimeZone("UTC"))

function numbered(number: number) {
  return reply({
    targets: Array.from({ length: number }, (_, index) => ({
      ...orders,
      name: `orders-${index}`,
      duration_ms: number,
    })),
  })
}

function shownNumber() {
  const { rows } = readPage()
  expect(rows.map(({ duration }) => duration)).toEqual(
    rows.map(() => `${rows.length}ms`)
  )
  return rows.length
}

describe("the requests", () => {
  test("start at once and then every two seconds", async () => {
    const checker = vi.fn(() => reply())
    await openDashboard(checker)
    expect(checker).toHaveBeenCalledTimes(1)

    for (let count = 1; count <= 10; count++) {
      await advance(1999)
      expect(checker).toHaveBeenCalledTimes(count)
      await advance(1)
      expect(checker).toHaveBeenCalledTimes(count + 1)
    }
  })

  test("go on while the checker can't be reached", async () => {
    const checker = vi.fn(failure)
    await openDashboard(checker)
    await advance(20_000)
    expect(checker).toHaveBeenCalledTimes(11)
  })

  test("bring in each new answer", async () => {
    let number = 0
    await openDashboard(() => numbered(++number))
    for (let count = 1; count <= 5; count++) {
      expect(shownNumber()).toBe(count)
      expectCurrent()
      await advance(2000)
    }
  })
})

describe("overlapping requests", () => {
  const orderings = [
    [1, 2, 3],
    [1, 3, 2],
    [2, 1, 3],
    [2, 3, 1],
    [3, 1, 2],
    [3, 2, 1],
  ]
  const outcomes = Array.from({ length: 8 }, (_, bits) =>
    [1, 2, 3].map((turn) => ((bits >> (turn - 1)) & 1) === 1)
  )
  const cases = orderings.flatMap((ordering) =>
    outcomes.map((good) => ({
      ordering,
      good,
      name: ordering
        .map((turn) => `${turn} ${good[turn - 1] ? "answered" : "failed"}`)
        .join(", then "),
    }))
  )

  test.each(cases)("end with $name", async ({ ordering, good }) => {
    const { requests, checker } = holdAnswers()
    await openDashboard(checker)
    requests[0].resolve(numbered(9))
    await advance(2000)
    await advance(2000)
    await advance(1900)
    await advance(100)
    expect(requests).toHaveLength(4)
    expect(shownNumber()).toBe(9)

    let latest = 0
    let shown = 9
    for (const turn of ordering) {
      requests[turn].resolve(good[turn - 1] ? numbered(turn) : failure())
      await advance(0)
      if (turn > latest) {
        latest = turn
        shown = good[turn - 1] ? turn : shown
      }
      expect(shownNumber()).toBe(shown)
      if (good[latest - 1]) {
        expectCurrent()
      } else {
        expect(expectOld().alert).toContain("Can't reach the checker")
      }
    }
  })

  test("don't let one that hangs hide newer answers", async () => {
    let asked = 0
    await openDashboard(() => {
      asked++
      return asked === 2 ? new Promise<Response>(() => {}) : numbered(asked)
    })
    for (let second = 0; second < 12; second++) {
      await advance(1000)
      expectCurrent()
    }
    expect(shownNumber()).toBe(7)
  })

  test.each([3000, 4900])(
    "are all shown in turn when each takes %d milliseconds",
    async (duration) => {
      let asked = 0
      await openDashboard(async () => {
        const number = ++asked
        await new Promise((resolve) => setTimeout(resolve, duration))
        return numbered(number)
      })
      await advance(duration - 1)
      expect(readPage().summary).toContain("Loading")
      await advance(1)
      for (let count = 1; count <= 6; count++) {
        expect(shownNumber()).toBe(count)
        expectCurrent()
        await advance(1999)
        expect(shownNumber()).toBe(count)
        expectCurrent()
        await advance(1)
      }
    }
  )
})

describe("the page's own five-second limit", () => {
  const forever = 3_600_000

  test("ends the wait for the first answer when the Node server hangs", async () => {
    const checker = vi.fn(() => reply())
    await openDashboard(checker, forever)
    await advance(4999)
    expect(readPage()).toMatchObject({ alert: "", rows: [] })
    expect(readPage().summary).toContain("Loading")

    await advance(1)
    expect(readPage().alert).toContain("Can't reach the checker")
    expect(readPage().rows).toEqual([])
    expect(checker).not.toHaveBeenCalled()
  })

  test("marks the rows as old when the Node server starts to hang", async () => {
    const page = await openDashboard(() => reply())
    page.slowServerBy(forever)
    await advance(6999)
    expectCurrent()

    await advance(1)
    expect(expectOld().alert).toContain("Can't reach the checker")

    page.slowServerBy(0)
    await advance(999)
    expectOld()
    await advance(1)
    expectCurrent()
  })

  test("ends each request, so that they don't pile up", async () => {
    const page = await openDashboard(() => reply(), forever)
    for (let count = 0; count < 20; count++) {
      expect(page.openRequests()).toBeLessThanOrEqual(3)
      await advance(1000)
    }
    await hideTab()
    await advance(0)
    expect(page.openRequests()).toBe(0)
    await showTab()
    expect(page.openRequests()).toBe(1)
  })

  test("doesn't count answers that come one millisecond late", async () => {
    await openDashboard(() => reply(), 5001)
    await advance(5000)
    for (let count = 0; count < 20; count++) {
      expect(readPage().alert).toContain("Can't reach the checker")
      expect(readPage().rows).toEqual([])
      await advance(500)
    }
  })

  test("doesn't let late answers bring old rows back to current", async () => {
    const page = await openDashboard(() => reply())
    page.slowServerBy(5001)
    await advance(7000)
    for (let count = 0; count < 20; count++) {
      expect(expectOld().alert).toContain("Can't reach the checker")
      await advance(500)
    }
  })

  test("counts an answer that comes one millisecond before it", async () => {
    await openDashboard(() => reply(), 4999)
    await advance(4999)
    for (let count = 0; count < 20; count++) {
      expectCurrent()
      await advance(500)
    }
  })
})

describe("ages", () => {
  async function openWithOneAnswer(now: string, probed_at: string) {
    const { requests, checker } = holdAnswers()
    await openDashboard(checker)
    requests[0].resolve(reply({ now, targets: [{ ...billing, probed_at }] }))
    await advance(0)
  }

  function age() {
    const { latest, rows } = expectCurrent()
    expect(latest).toBe(`Latest result ${rows[0].time}`)
    return rows[0].time
  }

  test.each([
    ["9.5 seconds", "2026-12-28T14:02:00Z", "2026-12-28T14:02:09.5Z", "9s ago", "10s ago"],
    ["59.5 seconds", "2026-12-28T14:02:00Z", "2026-12-28T14:02:59.5Z", "59s ago", "1m ago"],
    ["119.5 seconds", "2026-12-28T14:02:00Z", "2026-12-28T14:03:59.5Z", "1m ago", "2m ago"],
    ["almost an hour", "2026-12-28T14:00:00Z", "2026-12-28T14:59:59.5Z", "59m ago", "1h ago"],
    ["almost a day", "2026-12-28T14:00:00Z", "2026-12-29T13:59:59.5Z", "23h ago", "1d ago"],
    ["almost two days", "2026-12-28T14:00:00Z", "2026-12-30T13:59:59.5Z", "1d ago", "2d ago"],
    ["almost a year", "2026-01-01T00:00:00Z", "2026-12-31T23:59:59.5Z", "364d ago", "365d ago"],
  ])("grow on time after %s", async (_, probed_at, now, before, after) => {
    await openWithOneAnswer(now, probed_at)
    expect(age()).toBe(before)
    await advance(250)
    expect(age()).toBe(before)
    await advance(250)
    expect(age()).toBe(after)
  })

  test("grow every second while no answer comes", async () => {
    await openWithOneAnswer("2026-12-28T14:02:09Z", "2026-12-28T14:02:07Z")
    for (let seconds = 2; seconds < 9; seconds++) {
      expect(age()).toBe(`${seconds}s ago`)
      await advance(1000)
    }
    expectOld()
  })

  test.each([
    ["2026-12-28T14:02:09Z", "2026-12-28T14:02:07Z", "2s ago"],
    ["2026-12-28T14:02:09.1Z", "2026-12-28T14:02:07Z", "2s ago"],
    ["2026-12-28T14:02:09Z", "2026-12-28T14:02:07.1Z", "1s ago"],
    ["2026-12-28T14:02:09.123456789Z", "2026-12-28T14:02:07.123Z", "2s ago"],
    ["2026-12-28T14:02:09.123Z", "2026-12-28T14:02:07.124999999Z", "1s ago"],
    ["2027-01-01T00:00:01Z", "2026-12-31T23:59:59.999999Z", "1s ago"],
  ])("are the time from %s back to %s", async (now, probed_at, expected) => {
    await openWithOneAnswer(now, probed_at)
    expect(age()).toBe(expected)
  })

  test.each(["2026-12-28T14:02:09.001Z", "2026-12-28T15:02:09Z"])(
    "are never negative when the last target probe ended at %s",
    async (probed_at) => {
      await openWithOneAnswer("2026-12-28T14:02:09Z", probed_at)
      expect(age()).toBe("0s ago")
    }
  )

  test.each(["1970-01-01", "2026-12-28T13:00:00Z", "2099-01-01"])(
    "stay right when the browser's clock is set to %s",
    async (time) => {
      await openWithOneAnswer("2026-12-28T14:02:09Z", "2026-12-28T14:02:07Z")
      vi.setSystemTime(time)
      expect(age()).toBe("2s ago")
      await advance(1000)
      expect(age()).toBe("3s ago")

      vi.setSystemTime("2030-06-01")
      await advance(1000)
      expect(age()).toBe("4s ago")
    }
  )

  test.each(["stale", "failed", "hidden"])(
    "are right at once when the page was %s before",
    async (state) => {
      const good = () =>
        reply({ now: "2026-12-28T14:02:40Z", targets: [billing, orders] })
      const ages = [
        ["orders", "33s ago"],
        ["billing", "35s ago"],
      ]
      const times = () =>
        expectCurrent().rows.map(({ name, time }) => [name, time])
      let answer = good
      await openDashboard(() => answer())
      expect(times()).toEqual(ages)

      if (state === "hidden") {
        await hideTab()
      } else {
        answer = state === "stale" ? () => reply({ stale: true }) : failure
      }
      await advance(59_900)
      expectOld()
      answer = good
      await (state === "hidden" ? showTab() : advance(100))
      await advance(0)
      expect(times()).toEqual(ages)
      await advance(1000)
      expect(times()).toEqual([
        ["orders", "34s ago"],
        ["billing", "36s ago"],
      ])
    }
  )

  test("tell a target whose target probe hangs from the others", async () => {
    let seconds = 0
    const at = (offset: number) =>
      new Date(Date.UTC(2026, 11, 28, 14, 2, offset)).toISOString()
    await openDashboard(() => {
      const now = at(seconds)
      seconds += 2
      return reply({
        now,
        targets: [
          { ...billing, probed_at: at(-1) },
          { ...orders, probed_at: now },
        ],
      })
    })
    await advance(20_000)
    const { rows, latest } = expectCurrent()
    expect(rows.map(({ name, time }) => [name, time])).toEqual([
      ["orders", "0s ago"],
      ["billing", "21s ago"],
    ])
    expect(latest).toBe("Latest result 0s ago")
  })
})

describe("a hidden tab", () => {
  const before = {
    "before the first answer": async (checker: FakeAnswers) => {
      checker.answer = never
      await openDashboard(checker.ask)
    },
    "with current rows": async (checker: FakeAnswers) => {
      await openDashboard(checker.ask)
      expectCurrent()
    },
    "with a request open": async (checker: FakeAnswers) => {
      await openDashboard(checker.ask)
      checker.answer = never
      await advance(2500)
      expectCurrent()
    },
    "with stale rows": async (checker: FakeAnswers) => {
      checker.answer = () => reply({ stale: true })
      await openDashboard(checker.ask)
      expect(expectOld().alert).toContain("No new results")
    },
    "with rows and no checker": async (checker: FakeAnswers) => {
      await openDashboard(checker.ask)
      checker.answer = failure
      await advance(2000)
      expect(expectOld().alert).toContain("Can't reach the checker")
    },
    "without rows and no checker": async (checker: FakeAnswers) => {
      checker.answer = failure
      await openDashboard(checker.ask)
      expect(readPage().alert).toContain("Can't reach the checker")
    },
    "before any result": async (checker: FakeAnswers) => {
      checker.answer = () => reply({ targets: [search] })
      await openDashboard(checker.ask)
      expect(readPage().rows).toHaveLength(1)
    },
    "opened hidden": async (checker: FakeAnswers) => {
      await hideTab()
      await openDashboard(checker.ask)
      expect(checker.asked).toBe(0)
    },
  }

  type FakeAnswers = ReturnType<typeof fakeAnswers>

  function never() {
    return new Promise<Response>(() => {})
  }

  function fakeAnswers() {
    const checker = {
      asked: 0,
      answer: (): Response | Promise<Response> => reply(),
      ask: () => {
        checker.asked++
        return checker.answer()
      },
    }
    return checker
  }

  test.each(Object.entries(before))(
    "%s asks for nothing, then once when shown and every two seconds after",
    async (_, open) => {
      const checker = fakeAnswers()
      await open(checker)
      await hideTab()
      checker.asked = 0
      await advance(60_000)
      expect(checker.asked).toBe(0)

      checker.answer = () => reply()
      await showTab()
      expect(checker.asked).toBe(1)
      await advance(0)
      expectCurrent()
      await advance(1999)
      expect(checker.asked).toBe(1)
      await advance(1)
      expect(checker.asked).toBe(2)
      await advance(18_000)
      expect(checker.asked).toBe(11)
      expectCurrent()
    }
  )

  test("that is hidden and shown again and again never asks twice as often", async () => {
    const checker = fakeAnswers()
    await openDashboard(checker.ask)
    await hideTab()
    await hideTab()
    await showTab()
    await showTab()
    await hideTab()
    await showTab()
    await showTab()
    await advance(500)
    await showTab()
    checker.asked = 0
    await advance(1499)
    expect(checker.asked).toBe(0)
    await advance(1)
    expect(checker.asked).toBe(1)
    await advance(18_000)
    expect(checker.asked).toBe(10)

    await hideTab()
    await advance(60_000)
    expect(checker.asked).toBe(10)
  })

  test("has its rows marked as old before it is shown again", async () => {
    const checker = fakeAnswers()
    await openDashboard(checker.ask)
    const { rows } = expectCurrent()
    await hideTab()
    expect(expectOld().rows).toHaveLength(rows.length)

    checker.answer = never
    await showTab()
    expect(expectOld().alert).toBe("")
    await advance(4999)
    expect(expectOld().alert).toBe("")
    await advance(1)
    expect(expectOld().alert).toContain("Can't reach the checker")

    checker.answer = () => reply()
    await advance(2000)
    expectCurrent()
  })

  test.each([false, true])(
    "has rows without a result marked as old too, with stale %s",
    async (stale) => {
      const checker = fakeAnswers()
      checker.answer = () => reply({ stale, targets: [search] })
      await openDashboard(checker.ask)
      expect(readPage().rows[0].health).toBe("unknown")
      await hideTab()
      checker.answer = never
      await showTab()
      expectOld()
    }
  )

  test.each(["stale", "failed"])(
    "that was %s says so until an answer comes",
    async (state) => {
      const checker = fakeAnswers()
      await openDashboard(checker.ask)
      checker.answer =
        state === "stale" ? () => reply({ stale: true }) : failure
      await advance(2000)
      const page = expectOld()
      expect(page.alert).not.toBe("")

      await hideTab()
      checker.answer = never
      await showTab()
      expect(expectOld()).toEqual(page)
      await advance(1900)
      expect(expectOld()).toEqual(page)
    }
  )

  test("ignores the answer to a request from before", async () => {
    const { requests, checker } = holdAnswers()
    await openDashboard(checker)
    requests[0].resolve(numbered(1))
    await advance(2000)
    await hideTab()
    requests[1].resolve(numbered(2))
    await advance(0)
    expectOld()
    expect(shownNumber()).toBe(1)
    await showTab()
    await advance(0)
    expect(requests).toHaveLength(3)
    expectOld()
    expect(shownNumber()).toBe(1)

    requests[2].resolve(numbered(3))
    await advance(0)
    expectCurrent()
    expect(shownNumber()).toBe(3)
  })

  test("ignores the failure of a request from before", async () => {
    const { requests, checker } = holdAnswers()
    await openDashboard(checker)
    await hideTab()
    await advance(60_000)
    expect(readPage().alert).toBe("")
    await showTab()
    requests[0].reject(new TypeError("fetch failed"))
    await advance(0)
    expect(readPage().alert).toBe("")
    expect(readPage().summary).toContain("Loading")

    await advance(4999)
    expect(readPage().alert).toBe("")
    await advance(1)
    expect(readPage().alert).toContain("Can't reach the checker")
  })

  test("says nothing about the checker when it is opened hidden", async () => {
    await hideTab()
    await openDashboard(() => reply())
    await advance(60_000)
    expect(readPage()).toMatchObject({ alert: "", rows: [] })
    await showTab()
    await advance(0)
    expectCurrent()
  })
})
