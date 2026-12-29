import { screen, within } from "@testing-library/react"
import { beforeEach, describe, expect, test, vi } from "vitest"
import { advance, hideTab, openPage, showTab } from "./dashboard"
import {
  classesIn,
  expectCurrent,
  expectLoading,
  expectNoRows,
  expectOld,
  expectUnreachableWithRows,
  failure,
  focused,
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
import { clickWithMouse } from "./toolbar"

beforeEach(() => setTimeZone("UTC"))

const unknown = ["a", "b"].map(kinds["forwarded with unknown health"])
const lost = () => gateReply(unknown, { checker: "lost" })
const status = () => within(screen.getByRole("main")).getByRole("status")

describe("the banner", () => {
  test.each([
    ["UTC", "2026-12-29T14:02:19Z", "Dec 29, 14:02:19"],
    ["Asia/Kolkata", "2026-12-29T20:02:19.75Z", "Dec 30, 01:32:19"],
    ["America/New_York", "2027-01-01T03:02:09Z", "Dec 31, 22:02:09"],
  ])("says when the gate last answered, in %s at %s", async (zone, now, time) => {
    setTimeZone(zone)
    const { next } = await openGate(() => gateReply(mixed, { now }))
    vi.setSystemTime("1970-01-01")
    expect(expectCurrent().banner).toBeUndefined()
    for (let count = 0; count < 3; count++) {
      await next(failure)
      expect(expectUnreachableWithRows().banner).toBe(time)
    }
  })

  test("keeps the time of the last good answer and goes with the next one", async () => {
    const { next } = await openGate()
    await next(() => gateReply(mixed, { now: "2026-12-29T14:02:21Z" }))
    await next(failure)
    await next(() => gateReply(mixed, { now: "soon" }))
    expect(expectUnreachableWithRows().banner).toBe("Dec 29, 14:02:21")
    await next(mixed)
    expect(expectCurrent().banner).toBeUndefined()
  })

  test("is an alert between the header and the list", async () => {
    const { next } = await openGate()
    await next(failure)
    const alert = screen.getByRole("alert")
    const [header, banner] = screen.getByRole("main").children
    expect(header.tagName).toBe("HEADER")
    expect(banner).toBe(alert)
  })

  test.each(["the tab was hidden", "another page was open"])(
    "isn't there after %s until five seconds are over",
    async (how) => {
      const hidden = how === "the tab was hidden"
      const page = await openGate()
      page.prepare(never)
      await (hidden ? hideTab() : openPage("Checker"))
      await advance(60_000)
      await (hidden ? showTab() : openPage("Gate"))
      expect(expectOld()).toMatchObject({
        unreachable: false,
        banner: undefined,
        lastAnswerAt: "14:02:19",
      })
      await advance(4999)
      expect(expectOld().banner).toBeUndefined()
      await advance(1)
      expect(expectUnreachableWithRows().banner).toBe("Dec 29, 14:02:19")
    }
  )

  test("gives way to the header when the last answer had no routes", async () => {
    const { next } = await openGate(mixed)
    await next([])
    expect(expectCurrent().banner).toBeUndefined()
    await next(failure)
    expectNoRows("14:02:19")
    expect(readGate().banner).toBeUndefined()
  })

  test("keeps the selection and the focus when it comes and goes", async () => {
    const { next } = await openGate(unknown)
    clickWithMouse(row("b"))
    for (const answer of [failure, unknown, lost, failure, lost, unknown]) {
      await next(answer)
      expect([focused(), readGate().selected]).toEqual(["b", "b"])
    }
  })
})

describe("the strip for a lost checker", () => {
  test.each([
    ["lost", unknown, true],
    ["fresh", unknown, false],
    ["fresh", [kinds["forwarded without a target"]("a")], false],
    ["not_used", unknown, false],
    ["lost", [], true],
    ["lost", [route("a", { ...kinds["breaker open"]("a"), health: "unknown" })], true],
  ])("with a checker that is %s and routes %j is there: %s", async (checker, routes, there) => {
    await openGate(() => gateReply(routes, { checker }))
    expect(expectCurrent().strip).toBe(there)
  })

  test("comes and goes with the gate's answer", async () => {
    const { next } = await openGate(unknown)
    for (const [checker, there] of [
      ["lost", true],
      ["fresh", false],
      ["lost", true],
      ["not_used", false],
    ] as const) {
      await next(() => gateReply(unknown, { checker }))
      expect(expectCurrent().strip).toBe(there)
    }
  })

  test("is announced by a status that is there before it", async () => {
    const { next } = await openGate(unknown)
    const before = status()
    expect(before.textContent).toBe("")
    await next(lost)
    expect(status()).toBe(before)
    expect(before.textContent).toBe(
      "No recent health from the checker. Requests are forwarded"
    )
    expect(screen.queryByRole("alert")).toBeNull()
    await advance(1000)
    expect(status()).toBe(before)
  })

  test("is yellow and has a shape and words, not only the color", async () => {
    await openGate(lost)
    expect(classesIn(status())).toMatch(/\bbg-unknown/)
    const shape = status().querySelector("svg")!
    expect(shape.getAttribute("aria-hidden")).toBe("true")
    expect(shape.children.length).toBeGreaterThan(0)
  })

  test("gives way to the banner and comes back with the answer", async () => {
    const { next } = await openGate(lost)
    expect(expectCurrent().strip).toBe(true)
    await next(failure)
    expect(expectUnreachableWithRows().strip).toBe(false)
    await next(lost)
    expect(expectCurrent()).toMatchObject({ strip: true, banner: undefined })
  })

  test("goes while the page waits for an answer again", async () => {
    const page = await openGate(lost)
    page.prepare(never)
    await hideTab()
    expect(expectOld().strip).toBe(false)
    await showTab()
    await advance(3000)
    expect(expectOld()).toMatchObject({ strip: false, banner: undefined })
    page.prepare(lost)
    await advance(2000)
    expect(expectCurrent().strip).toBe(true)
  })

  test("isn't there without rows", async () => {
    const page = await openGate(() => gateReply([], { checker: "lost" }))
    await page.next(failure)
    expectNoRows("14:02:19")
    page.prepare(never)
    await hideTab()
    await showTab()
    expectNoRows("14:02:19")
  })

  test("isn't there after an empty answer and a hidden tab", async () => {
    const page = await openGate(() => gateReply([], { checker: "lost" }))
    page.prepare(never)
    await hideTab()
    await showTab()
    expectLoading()
  })
})
