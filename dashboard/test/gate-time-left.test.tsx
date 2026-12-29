import { cleanup, screen } from "@testing-library/react"
import { beforeEach, describe, expect, test, vi } from "vitest"
import { advance, hideTab, holdAnswers, openPage, showTab } from "./dashboard"
import {
  expectCurrent,
  expectOld,
  expectUnreachableWithRows,
  failure,
  focused,
  gateReply,
  kinds,
  never,
  openGate,
  route,
  row,
} from "./gate"
import { setTimeZone } from "./reading"
import { clickWithMouse } from "./toolbar"

beforeEach(() => setTimeZone("UTC"))

const second = 1000
const minute = 60 * second
const hour = 60 * minute
const gateStart = Date.parse("2026-12-29T14:02:19.000Z")

type OpenBreaker = {
  name?: string
  left: number
  openFor?: number
  reason?: "breaker_open" | "unhealthy"
  ready?: boolean
}

const iso = (time: number) => new Date(time).toISOString()

function openRoute(
  now: number,
  {
    name = "orders",
    left,
    openFor = 30 * second,
    reason = "breaker_open",
    ready = false,
  }: OpenBreaker
) {
  return route(name, {
    ...(ready
      ? { handling: "ready_to_test" }
      : { handling: "turned_away", reason }),
    health: reason === "unhealthy" ? "unhealthy" : "healthy",
    breaker: { state: "open", opened_at: iso(now + left - openFor) },
    settings: { ...route(name).settings, breaker_open_ms: openFor },
  })
}

function answerWithLeft(...breakers: OpenBreaker[]) {
  return gateReply(
    breakers.map((breaker) => openRoute(gateStart, breaker)),
    { now: iso(gateStart) }
  )
}

function runningGate(...breakers: OpenBreaker[]) {
  let started: number | undefined
  const clock = { set: 0 }
  function answer() {
    started ??= performance.now()
    const passed = performance.now() - started
    const now = gateStart + passed + clock.set
    return gateReply(
      breakers.map((breaker) => {
        const left = breaker.left - passed
        const ready = left <= 0 && breaker.reason !== "unhealthy"
        return openRoute(now, { ...breaker, left, ready })
      }),
      { now: iso(now) }
    )
  }
  return { answer, clock }
}

function shown(name = "orders") {
  return expectCurrent().rows.find((shown) => shown.name === name)!
}

function inMilliseconds(left: string | undefined) {
  if (left === "less than 1s left") {
    return 0
  }
  const units = { h: hour, m: minute, s: second }
  return [...left!.matchAll(/(\d+)([hms])/g)].reduce(
    (sum, [, amount, unit]) =>
      sum + Number(amount) * units[unit as keyof typeof units],
    0
  )
}

describe("the time an open breaker has left", () => {
  test.each<[number, string | undefined]>([
    [1, "less than 1s left"],
    [999, "less than 1s left"],
    [1000, "1s left"],
    [1001, "1s left"],
    [1999, "1s left"],
    [2000, "2s left"],
    [59_999, "59s left"],
    [minute, "1m left"],
    [minute + second, "1m 1s left"],
    [hour - 1, "59m 59s left"],
    [hour, "1h left"],
    [hour + 2 * minute + 3 * second, "1h 2m 3s left"],
    [26 * hour, "26h left"],
  ])("with %i ms in the answer is %j", async (left, text) => {
    await openGate(() => answerWithLeft({ left, openFor: 48 * hour }))
    expect(shown()).toMatchObject({ breaker: "open", left: text })
  })

  test.each<[string, OpenBreaker, string | undefined]>([
    ["0 ms, turned away for the breaker", { left: 0 }, "less than 1s left"],
    ["0 ms, unhealthy", { left: 0, reason: "unhealthy" }, undefined],
    ["1 ms, unhealthy", { left: 1, reason: "unhealthy" }, "less than 1s left"],
    ["-1 ms, turned away for the breaker", { left: -1 }, undefined],
    ["-1 ms, unhealthy", { left: -1, reason: "unhealthy" }, undefined],
    ["hours over, unhealthy", { left: -5 * hour, reason: "unhealthy" }, undefined],
    ["1 ms, but ready to test", { left: 1, ready: true }, undefined],
    ["9 s, but ready to test", { left: 9000, ready: true }, undefined],
  ])("with %s in the answer stays what it is", async (_, breaker, text) => {
    const { requests } = await openHeld(answerWithLeft(breaker))
    expect(shown()).toMatchObject({ breaker: "open", left: text })
    await advance(4000)
    expect(requests.length).toBeGreaterThan(0)
    expect(shown().left).toBe(text)
  })

  test.each([
    ["2026-12-29T14:02:19Z", "2026-12-29T14:02:07Z", "18s left"],
    ["2026-12-29T14:02:19.25Z", "2026-12-29T14:02:07Z", "17s left"],
    ["2026-12-29T14:02:19Z", "2026-12-29T14:02:07.25Z", "18s left"],
    ["2026-12-29T14:02:19.123456789Z", "2026-12-29T14:02:07.123456Z", "18s left"],
    ["2026-12-29T14:02:19.123999Z", "2026-12-29T14:01:49.123001Z", "less than 1s left"],
  ])("is right for now %s and opened_at %s", async (now, opened_at, left) => {
    await openGate(() =>
      gateReply(
        [
          route("orders", {
            handling: "turned_away",
            reason: "breaker_open",
            breaker: { state: "open", opened_at },
          }),
        ],
        { now }
      )
    )
    expect(shown().left).toBe(left)
  })

  test("is each route's own", async () => {
    await openGate(() =>
      answerWithLeft(
        { name: "a", left: 5 * second },
        { name: "b", left: 50 * second, openFor: minute },
        { name: "c", left: 9 * second, reason: "unhealthy" },
        { name: "d", left: -second, ready: true }
      )
    )
    const left = () => expectCurrent().rows.map((row) => row.left)
    expect(left()).toEqual(["5s left", "50s left", "9s left", undefined])
    await advance(1000)
    expect(left()).toEqual(["4s left", "49s left", "8s left", undefined])
  })
})

function openHeld(first: Response) {
  const held = holdAnswers()
  let given: Response | undefined = first
  return openGate(() => {
    const answer = given
    given = undefined
    return answer ?? held.program(new Request("http://gate.test"))
  }).then((page) => ({ ...page, requests: held.requests }))
}

describe("the countdown", () => {
  test("goes on between two answers and ends at less than 1s", async () => {
    await openHeld(answerWithLeft({ left: 3 * second }))
    const seen: (string | undefined)[] = []
    for (let step = 0; step < 18; step++) {
      const { left, handling } = shown()
      expect(handling).toBe("Turned away: breaker open")
      if (left !== seen.at(-1)) {
        seen.push(left)
      }
      await advance(250)
    }
    expect(seen).toEqual(["3s left", "2s left", "1s left", "less than 1s left"])
  })

  test("is never off by more than a tick, and never goes up", async () => {
    const { answer } = runningGate({ left: 30 * second })
    await openGate(answer)
    let before = Infinity
    for (let passed = 0; passed < 30 * second; passed += 125) {
      const { left, handling } = shown()
      expect(handling).toBe("Turned away: breaker open")
      const now = inMilliseconds(left)
      expect(now).toBeLessThanOrEqual(before)
      expect(now).toBeLessThanOrEqual(30 * second - passed + 250)
      expect(now).toBeGreaterThan(30 * second - passed - second)
      before = now
      await advance(125)
    }
    await advance(2000)
    expect(shown()).toMatchObject({ handling: "Ready to test", left: undefined })
  })

  test.each([400, 1900, 4900])(
    "never goes up when each answer takes %i ms",
    async (delay) => {
      const { answer } = runningGate({ left: 25 * second })
      await openGate(async () => {
        const response = answer()
        await new Promise((resolve) => setTimeout(resolve, delay))
        return response
      })
      await advance(delay)
      let before = Infinity
      for (let step = 0; step < 90; step++) {
        const { left, handling } = shown()
        if (handling === "Ready to test") {
          break
        }
        const now = inMilliseconds(left)
        expect(now).toBeLessThanOrEqual(before)
        before = now
        await advance(250)
      }
      expect(before).toBeLessThan(5 * second)
    }
  )

  test("isn't changed by an earlier answer that arrives late", async () => {
    const { requests } = await openHeld(answerWithLeft({ left: 20 * second }))
    await advance(4000)
    expect(requests).toHaveLength(2)
    requests[1].resolve(answerWithLeft({ left: 16 * second }))
    await advance(0)
    expect(shown().left).toBe("16s left")
    requests[0].resolve(answerWithLeft({ left: 18 * second }))
    await advance(0)
    expect(shown().left).toBe("16s left")
  })

  test.each(["1970-01-01T00:00:00Z", "2099-01-01T00:00:00Z"])(
    "isn't changed by a browser clock that is set to %s",
    async (time) => {
      const { answer } = runningGate({ left: 20 * second })
      const page = await openGate(answer)
      await advance(500)
      vi.setSystemTime(time)
      await advance(500)
      expect(shown().left).toBe("19s left")
      await advance(1000)
      expect(shown().left).toBe("18s left")
      page.prepare(never)
      vi.setSystemTime("2026-12-29T14:02:19Z")
      await advance(3000)
      expect(shown().left).toBe("15s left")
    }
  )

  test.each([-hour, hour])(
    "isn't changed by a gate clock that is set by %i ms",
    async (change) => {
      const { answer, clock } = runningGate({ left: 20 * second })
      await openGate(answer)
      await advance(1000)
      clock.set = change
      await advance(1000)
      expect(shown().left).toBe("18s left")
      await advance(1000)
      expect(shown().left).toBe("17s left")
    }
  )

  test("starts again when the breaker opens again", async () => {
    const { next } = await openGate(() => answerWithLeft({ left: 2 * second }))
    await next([kinds.testing("orders")])
    expect(shown().left).toBeUndefined()
    await next(() => answerWithLeft({ left: 30 * second }))
    expect(shown().left).toBe("30s left")
  })

  test("takes the settings of each answer", async () => {
    const { next } = await openGate(() => answerWithLeft({ left: 9 * second }))
    await next(() => answerWithLeft({ left: 90 * second, openFor: 2 * minute }))
    expect(shown().left).toBe("1m 30s left")
  })

  test("of an unhealthy route ends and then leaves only open", async () => {
    const { answer } = runningGate({ left: 3 * second, reason: "unhealthy" })
    await openGate(answer)
    const seen: (string | undefined)[] = []
    for (let step = 0; step < 40; step++) {
      const { left, handling, breaker } = shown()
      expect([handling, breaker]).toEqual(["Turned away: unhealthy", "open"])
      if (step === 0 || left !== seen.at(-1)) {
        seen.push(left)
      }
      await advance(250)
    }
    expect(seen).toEqual([
      "3s left",
      "2s left",
      "1s left",
      "less than 1s left",
      undefined,
    ])
  })

  test("doesn't move the focus, the selection or the list", async () => {
    const { answer } = runningGate(
      { name: "a", left: 12 * second },
      { name: "b", left: 14 * second }
    )
    await openGate(answer)
    clickWithMouse(row("b"))
    const button = row("b")
    const scroll = vi.spyOn(Element.prototype, "scrollIntoView")
    for (let time = 0; time < 11; time++) {
      await advance(1000)
      expect(shown("b").left).toBe(`${13 - time}s left`)
      expect([focused(), expectCurrent().selected]).toEqual(["b", "b"])
      expect(row("b")).toBe(button)
    }
    expect(scroll).not.toHaveBeenCalled()
    scroll.mockRestore()
  })
})

describe("the countdown and old data", () => {
  const opened = "14:02:07"
  const openedAt = "2026-12-29T14:02:07Z"
  const kindsOfOld = [
    kinds["breaker open"]("a"),
    kinds["ready to test"]("b"),
    kinds["unhealthy with an open breaker"]("c"),
  ]

  test("gives way to the time each breaker opened, for as long as it lasts", async () => {
    const { next } = await openGate(kindsOfOld)
    for (let time = 0; time < 3; time++) {
      await next(failure)
      expect(
        expectUnreachableWithRows().rows.map(({ openedAt }) => openedAt)
      ).toEqual([opened, "14:00:07", opened])
    }
    await advance(hour)
    expect(expectUnreachableWithRows().rows[0].openedAt).toBe(opened)
  })

  test.each([
    ["Asia/Kolkata", "19:32:07"],
    ["America/New_York", "09:02:07"],
  ])("says the opening time in %s", async (zone, time) => {
    setTimeZone(zone)
    const { next } = await openGate([kinds["breaker open"]("a")])
    vi.setSystemTime("1970-01-01")
    await next(failure)
    expect(expectOld().rows[0].openedAt).toBe(time)
  })

  test("goes on until a request has taken five seconds", async () => {
    const page = await openGate(() => answerWithLeft({ left: 20 * second }))
    page.prepare(never)
    await advance(6999)
    expect(shown().left).toBe("13s left")
    await advance(1)
    expect(expectUnreachableWithRows().rows[0].openedAt).toBe("14:02:09")
  })

  test.each(["the gate was gone", "the tab was hidden", "another page was open"])(
    "is right at once after %s for an hour",
    async (how) => {
      const page = await openGate(() => answerWithLeft({ left: 20 * second }))
      if (how === "the gate was gone") {
        await page.next(failure)
      } else if (how === "the tab was hidden") {
        await hideTab()
        expect(expectOld().rows[0].openedAt).toBe("14:02:09")
      } else {
        await openPage("Checker")
      }
      await advance(hour)
      page.prepare(() =>
        gateReply([kinds["breaker open"]("orders")], {
          now: "2026-12-29T14:02:19Z",
        })
      )
      await (how === "the tab was hidden" ? showTab() : openPage("Gate"))
      await advance(how === "the gate was gone" ? 2000 : 0)
      expect(shown().left).toBe("18s left")
      await advance(1000)
      expect(shown().left).toBe("17s left")
    }
  )

  test("shows old rows without a countdown until the first answer", async () => {
    const page = await openGate(() =>
      gateReply([
        route("orders", {
          handling: "turned_away",
          reason: "breaker_open",
          breaker: { state: "open", opened_at: openedAt },
        }),
      ])
    )
    await openPage("Checker")
    page.prepare(never)
    await openPage("Gate")
    for (let time = 0; time < 4; time++) {
      expect(expectOld()).toMatchObject({
        unreachable: false,
        rows: [{ breaker: "open", openedAt: opened }],
      })
      await advance(1000)
    }
  })

  test("shows closed breakers after a gate that was started again", async () => {
    const page = await openGate(kindsOfOld)
    page.prepare(never)
    await advance(7000)
    expectUnreachableWithRows()
    page.prepare(failure)
    await advance(4000)
    expectUnreachableWithRows()
    await page.next(["a", "b", "c"].map((name) => route(name)))
    expect(expectCurrent()).toMatchObject({
      summary: "All 3 routes are forwarding requests",
      rows: ["a", "b", "c"].map((name) => ({
        name,
        breaker: "closed, 0 of 5",
        left: undefined,
      })),
    })
  })
})

describe("no timer", () => {
  const withCountdown = () => answerWithLeft({ left: 20 * second })

  test("runs while the tab is hidden, the page is old or it is gone", async () => {
    const page = await openGate(withCountdown)
    await advance(600)
    await hideTab()
    expect(vi.getTimerCount()).toBe(0)
    await showTab()
    await advance(0)
    expectCurrent()
    await page.next(failure)
    expect(vi.getTimerCount()).toBe(1)
    await page.next(withCountdown)
    expect(shown().left).toBe("20s left")
    expect(vi.getTimerCount()).toBe(2)
    cleanup()
    expect(vi.getTimerCount()).toBe(0)
  })

  test("of this page runs while another page is open", async () => {
    await openGate(withCountdown)
    await openPage("Checker")
    const main = () => screen.getByRole("main").textContent
    expect(main()).not.toMatch(/left/)
    await advance(10_000)
    const gate = [...document.querySelectorAll("main")].find(
      (page) => page.querySelector("h1")!.textContent === "Gate"
    )!
    const before = gate.textContent
    await advance(10_000)
    expect(gate.textContent).toBe(before)
    expect(before).not.toMatch(/left/)
    await hideTab()
    expect(vi.getTimerCount()).toBe(0)
  })
})
