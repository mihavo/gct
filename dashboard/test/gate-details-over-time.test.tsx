import { cleanup } from "@testing-library/react"
import { beforeEach, describe, expect, onTestFinished, test, vi } from "vitest"
import {
  advance,
  followLink,
  goBack,
  hideTab,
  holdAnswers,
  openPage,
  showTab,
} from "./dashboard"
import {
  details,
  expectCurrent,
  expectOld,
  expectUnreachableWithRows,
  failure,
  gateReply,
  kindNames,
  kinds,
  mixed,
  mixedInOrder,
  never,
  openGate,
  readDetails,
  readGate,
  route,
  row,
  type FakeRoute,
} from "./gate"
import { setTimeZone } from "./reading"
import { clickWithMouse, press } from "./toolbar"

beforeEach(() => setTimeZone("UTC"))

const second = 1000
const gateStart = Date.parse("2026-12-29T14:02:19.000Z")

function openRoute(left: number, changes: Partial<FakeRoute> = {}, openFor = 30 * second) {
  return route("orders", {
    handling: "turned_away",
    reason: "breaker_open",
    breaker: {
      state: "open",
      opened_at: new Date(gateStart + left - openFor).toISOString(),
    },
    settings: { ...route("orders").settings, breaker_open_ms: openFor },
    ...changes,
  })
}

const unhealthy = { reason: "unhealthy", health: "unhealthy" }

function shown() {
  const { rows, selected } = expectCurrent()
  const { left } = rows.find(({ name }) => name === selected)!
  const { value, bars } = readDetails()!.box
  return { list: left, box: value, bars }
}

async function openThenHold(routes: FakeRoute[]) {
  const held = holdAnswers()
  const page = await openGate(routes)
  page.prepare(() => held.program(new Request("http://gate.test")))
  return { ...page, requests: held.requests }
}

describe("the time left in the details", () => {
  test.each<[number, string]>([
    [1, "less than 1s left"],
    [999, "less than 1s left"],
    [1000, "1s left"],
    [1500, "1s left"],
    [59_999, "59s left"],
    [60_000, "1m left"],
    [90_000, "1m 30s left"],
    [3_600_000, "1h left"],
    [90_061_001, "25h 1m 1s left"],
  ])("with %i ms in the answer is %j, as in the list", async (left, text) => {
    await openGate([openRoute(left, {}, 200_000_000)])
    expect(shown()).toMatchObject({ list: text, box: [text] })
  })

  test("goes down with the list at every moment and ends at less than 1s", async () => {
    await openThenHold([openRoute(4 * second)])
    const seen: string[] = []
    let before = Infinity
    for (let passed = 0; passed < 6500; passed += 125) {
      const { list, box, bars } = shown()
      expect(box).toEqual([list])
      expect(bars).toHaveLength(1)
      expect(bars[0]).toBeLessThanOrEqual(before)
      expect(bars[0]).toBeGreaterThanOrEqual(0)
      expect(
        Math.abs(bars[0] - Math.max(0, (4000 - passed) / 300))
      ).toBeLessThanOrEqual(1)
      before = bars[0]
      if (box[0] !== seen.at(-1)) {
        seen.push(box[0])
      }
      await advance(125)
    }
    expect(seen).toEqual([
      "4s left",
      "3s left",
      "2s left",
      "1s left",
      "less than 1s left",
    ])
    expect(before).toBe(0)
    expect(readDetails()).toMatchObject({
      handling: "Turned away: breaker open",
      steps: [{}, {}, {}, ["Breaker", "handling", "open", "requests stop here"], {}],
    })
  })

  test("goes up once with the list when an answer arrives late", async () => {
    const { requests } = await openThenHold([openRoute(20 * second)])
    await advance(4750)
    expect(shown()).toMatchObject({ list: "15s left", box: ["15s left"] })
    expect(requests).toHaveLength(2)

    requests[0].resolve(gateReply([openRoute(18 * second)]))
    await advance(0)
    expect(shown()).toMatchObject({ list: "18s left", box: ["18s left"] })

    requests[1].resolve(gateReply([openRoute(16 * second)]))
    await advance(0)
    expect(shown()).toMatchObject({ list: "16s left", box: ["16s left"] })
    await advance(1250)
    expect(shown()).toMatchObject({ list: "14s left", box: ["14s left"] })
  })

  test.each<[string, number, object]>([
    ["just over, unhealthy", 0, unhealthy],
    ["over for a while, unhealthy", -9 * second, unhealthy],
    ["over, turned away for the breaker", -1, {}],
  ])("isn't there when it was %s, in the answer", async (_, left, changes) => {
    await openThenHold([openRoute(left, changes)])
    for (let step = 0; step < 8; step++) {
      expect(shown()).toEqual({ list: undefined, box: [], bars: [] })
      await advance(500)
    }
  })

  test("of an unhealthy route goes down and then leaves the box empty", async () => {
    const { next } = await openGate([openRoute(2 * second, unhealthy)])
    expect(shown().box).toEqual(["2s left"])
    await advance(1000)
    expect(shown().box).toEqual(["1s left"])
    await next([openRoute(0, unhealthy)])
    expect(shown().box).toEqual([])
    expect(readDetails()!.box.state).toBe("Open, not in use")
  })

  test("is the selected route's own", async () => {
    await openThenHold([
      openRoute(9 * second),
      { ...openRoute(50 * second, {}, 100 * second), name: "stock" },
    ])
    expect(shown()).toEqual({ list: "9s left", box: ["9s left"], bars: [30] })
    clickWithMouse(row("stock"))
    expect(shown()).toEqual({ list: "50s left", box: ["50s left"], bars: [50] })
    await advance(1000)
    expect(shown().box).toEqual(["49s left"])
    press("ArrowUp")
    expect(shown().box).toEqual(["8s left"])
  })

  test("changes no element, and nothing announces it", async () => {
    await openThenHold([openRoute(20 * second)])
    const changed: MutationRecord[] = []
    const observer = new MutationObserver((records) => {
      changed.push(...records)
    })
    observer.observe(details()!, {
      attributes: true,
      characterData: true,
      childList: true,
      subtree: true,
    })
    onTestFinished(() => observer.disconnect())
    await advance(3000)
    expect(shown().box).toEqual(["17s left"])
    expect(new Set(changed.map(({ type }) => type))).toEqual(
      new Set(["characterData", "attributes"])
    )
    expect(
      changed.filter(
        ({ type, attributeName, target }) =>
          type === "characterData"
            ? !/^\d+s left$/.test(target.textContent ?? "")
            : attributeName !== "style"
      )
    ).toEqual([])
    const live = "[aria-live], [role=alert], [role=status], [role=timer], output"
    expect(details()!.querySelector(live)).toBeNull()
    expect(details()!.closest(live)).toBeNull()
  })
})

describe("the details of old data", () => {
  test("replace the time left by the opening time after five seconds", async () => {
    await openThenHold([openRoute(20 * second)])
    await advance(6999)
    expect(shown().box).toEqual(["13s left"])
    await advance(1)
    expectUnreachableWithRows()
    expect(readDetails()).toMatchObject({
      handling: "Was turned away: breaker open",
      box: { state: "Was open", value: ["Opened at 14:02:09"], bars: [] },
    })
    await advance(3_600_000)
    expectUnreachableWithRows()
    expect(readDetails()!.box.value).toEqual(["Opened at 14:02:09"])
  })

  test.each(["the tab is hidden", "another page is open"])(
    "are old at once when %s, and right with the next answer",
    async (how) => {
      const page = await openGate([openRoute(20 * second)])
      page.prepare(never)
      if (how === "the tab is hidden") {
        await hideTab()
        expectOld()
        expect(readDetails()!.box.value).toEqual(["Opened at 14:02:09"])
        await advance(60_000)
        await showTab()
      } else {
        await openPage("Checker")
        await advance(60_000)
        await openPage("Gate")
      }
      expectOld()
      expect(readDetails()!.box.value).toEqual(["Opened at 14:02:09"])
      await page.next([openRoute(12 * second)])
      expect(shown()).toMatchObject({ list: "12s left", box: ["12s left"] })
    }
  )

  test.each([
    ["Asia/Kolkata", "19:32:07"],
    ["America/New_York", "09:02:07"],
  ])("say the opening time in %s", async (zone, time) => {
    setTimeZone(zone)
    const { next } = await openGate([kinds["breaker open"]("orders")])
    await next(failure)
    expect(readDetails()!.box.value).toEqual([`Opened at ${time}`])
  })
})

describe("the details follow the selected route", () => {
  const without = (name: string) => mixed.filter((other) => other.name !== name)
  const shownName = () => {
    readGate()
    return readDetails()?.name
  }

  test("with every click and key", async () => {
    await openGate()
    expect(shownName()).toBe(mixedInOrder[0])
    for (const name of mixedInOrder.toReversed()) {
      clickWithMouse(row(name))
      expect(shownName()).toBe(name)
    }
    for (const name of mixedInOrder.slice(1)) {
      press("ArrowDown")
      expect(shownName()).toBe(name)
    }
  })

  test("through every state and both groups", async () => {
    const { next } = await openGate()
    clickWithMouse(row("orders"))
    for (const kind of [...kindNames, ...kindNames.toReversed()]) {
      await next([...without("orders"), kinds[kind]("orders")])
      expectCurrent()
      expect(shownName()).toBe("orders")
      await next(failure)
      expectOld()
      expect(shownName()).toBe("orders")
    }
  })

  test("to the first one when it leaves, also after it is back", async () => {
    const { next } = await openGate()
    clickWithMouse(row("stock"))
    await next(without("stock"))
    expect(shownName()).toBe("auth")
    await next(mixed)
    expect(shownName()).toBe("auth")
  })

  test("to the first one when it is renamed", async () => {
    const { next } = await openGate()
    clickWithMouse(row("stock"))
    await next([...without("stock"), route("stock-2", { prefix: "/stock" })])
    expect(shownName()).toBe("auth")
  })

  test("until the last route goes, and start again with the first one", async () => {
    const { next } = await openGate([route("stock")])
    expect(shownName()).toBe("stock")
    await next([])
    expectCurrent()
    expect(details()).toBeNull()
    await next(failure)
    readGate()
    expect(details()).toBeNull()
    await next(mixed)
    expect(shownName()).toBe("auth")
  })

  test("from the address, a click, another page and back", async () => {
    const page = await openGate(mixed, { address: "/gate?route=billing" })
    expect(shownName()).toBe("billing")
    clickWithMouse(row("search"))
    expect(shownName()).toBe("search")
    await openPage("Checker")
    expect(details()).toBeNull()
    page.prepare(never)
    await openPage("Gate")
    expectOld()
    expect(shownName()).toBe("search")
    await page.next(mixed.toReversed())
    expect(shownName()).toBe("search")
    await openPage("Checker")
    await followLink("/gate?route=stock")
    expect(shownName()).toBe("stock")
    await openPage("Checker")
    await goBack()
    expect(shownName()).toBe("stock")
  })

  test("from the address to the first one when no route has the name", async () => {
    const { next } = await openGate(mixed, { address: "/gate?route=new" })
    expect(shownName()).toBe("auth")
    await next([...mixed, route("new")])
    expect(shownName()).toBe("auth")
  })

  test("and take over all that changed in an answer", async () => {
    const { next } = await openGate([route("orders")])
    const changed = {
      ...route("orders", { prefix: "/new", breaker: { state: "closed", failed_in_a_row: 6 } }),
      settings: {
        upstream_timeout_ms: 1,
        retries: 7,
        retry_delay_ms: 2,
        breaker_failure_threshold: 9,
        breaker_open_ms: 3,
      },
    }
    const rate_limit = { bucket_size: 4, refill_tokens: 2, refill_per_ms: 60_000 }
    await next(() => gateReply([changed], { rate_limit }))
    expectCurrent()
    expect(readDetails()).toMatchObject({
      prefix: "/new",
      box: { state: "Closed", value: ["6 of 9", "failures in a row"] },
      rateLimit: "Burst of 4, then 2 per minute",
      settings: ["1ms", "7", "2ms", "9 failures in a row", "3ms"],
    })
  })

  test("and the checker, when the gate stops or starts using it", async () => {
    const routes = [kinds["forwarded with unknown health"]("orders")]
    const { next } = await openGate(() => gateReply(routes))
    for (const [checker, step] of [
      ["not_used", ["Health", "empty", "not used", ""]],
      ["lost", ["Health", "check", "unknown", "passed"]],
      ["not_used", ["Health", "empty", "not used", ""]],
      ["fresh", ["Health", "check", "unknown", "passed"]],
    ] as const) {
      await next(() => gateReply(routes, { checker }))
      expectCurrent()
      expect(readDetails()!.steps[2]).toEqual(step)
    }
  })

  test("and are gone with the page", async () => {
    await openGate()
    cleanup()
    expect(vi.getTimerCount()).toBe(0)
    expect(document.querySelector("[aria-label='Selected route']")).toBeNull()
  })
})
