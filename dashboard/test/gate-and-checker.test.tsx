import { screen } from "@testing-library/react"
import { beforeEach, describe, expect, test, vi } from "vitest"
import {
  advance,
  followLink,
  hideTab,
  openDashboardAt,
  openPage,
  showTab,
} from "./dashboard"
import * as gate from "./gate"
import {
  expectCurrent,
  expectOld,
  readPage,
  reply,
  setTimeZone,
} from "./reading"
import {
  clickWithMouse,
  failure,
  filterBy,
  focused,
  press,
  row,
  tabStop,
  target,
} from "./toolbar"

beforeEach(() => setTimeZone("UTC"))

const shared = ["auth", "orders", "search", "stock"]

async function openBoth(address = "/checker") {
  const answers = {
    checker: () => reply({ targets: shared.map((name) => target(name)) }),
    gate: () => gate.gateReply(shared.map((name) => gate.route(name))),
  }
  const programs = {
    checker: vi.fn((_: Request) => answers.checker()),
    gate: vi.fn((_: Request) => answers.gate()),
  }
  const page = await openDashboardAt(address, programs)
  return { ...page, answers, ...programs }
}

describe("the Checker and the Gate page", () => {
  test("each remember their own selection, focus and filter", async () => {
    await openBoth()
    clickWithMouse(row("stock"))
    filterBy("healthy")
    await openPage("Gate")
    expect(gate.expectCurrent().selected).toBe("auth")
    clickWithMouse(gate.row("search"))
    press("ArrowUp")
    expect(gate.expectCurrent().selected).toBe("orders")

    await openPage("Checker")
    expect(readPage()).toMatchObject({
      selected: "stock",
      filter: "healthy",
      alert: "",
    })
    expect(tabStop()).toBe("stock")
    row("stock").focus()
    press("Home")
    expect([focused(), readPage().selected]).toEqual(["auth", "auth"])

    await openPage("Gate")
    expect(gate.expectCurrent().selected).toBe("orders")
  })

  test("each read only their own name from the address", async () => {
    await openBoth("/checker?target=stock&route=search")
    expect(readPage().selected).toBe("stock")
    await followLink("/gate?target=stock")
    expect(gate.expectCurrent().selected).toBe("auth")
    await followLink("/gate?target=stock&route=search")
    expect(gate.expectCurrent().selected).toBe("search")
    await followLink("/checker?route=orders")
    expect(readPage().selected).toBe("stock")
  })

  test("take turns asking, and never both", async () => {
    const { checker, gate } = await openBoth()
    const asked = () => [checker.mock.calls.length, gate.mock.calls.length]
    await advance(10_000)
    expect(asked()).toEqual([6, 0])
    await openPage("Gate")
    await advance(10_000)
    expect(asked()).toEqual([6, 6])
    await hideTab()
    await advance(10_000)
    await showTab()
    await advance(10_000)
    expect(asked()).toEqual([6, 12])
    await openPage("Checker")
    await advance(10_000)
    expect(asked()).toEqual([12, 12])
  })

  test("each say only that their own program can't be reached", async () => {
    const { answers } = await openBoth()
    answers.checker = failure
    await advance(2000)
    expect(readPage().alert).toContain("Can't reach the checker")
    await openPage("Gate")
    expect(gate.expectCurrent().unreachable).toBe(false)

    answers.gate = failure
    answers.checker = () => reply()
    await advance(2000)
    gate.expectUnreachableWithRows()
    await openPage("Checker")
    expect(readPage().alert).toBe("")
    expect(screen.getByRole("main").textContent).not.toMatch(/\b(was|were)\b/)
  })

  test("aren't changed by what the other one shows", async () => {
    const { answers } = await openBoth()
    await openPage("Gate")
    clickWithMouse(gate.row("stock"))
    await openPage("Checker")
    answers.checker = () => reply({ targets: [target("other")] })
    await advance(2000)
    expect(readPage().selected).toBe("other")
    await openPage("Gate")
    expect(gate.expectCurrent()).toMatchObject({
      selected: "stock",
      groups: [{ title: "Forwarding", names: shared }],
    })
  })

  test("can both be read while the other one is hidden with its own times", async () => {
    const { answers } = await openBoth("/gate")
    answers.gate = () =>
      gate.gateReply([gate.kinds["breaker open"]("orders")], {
        checker: "lost",
      })
    await advance(2000)
    expect(gate.expectCurrent()).toMatchObject({
      strip: true,
      rows: [{ left: "18s left" }],
    })

    await openPage("Checker")
    expect(document.body.textContent).toContain("opened at 14:02:07")
    expectCurrent()
    expect(screen.queryByRole("status")).toBeNull()
    answers.checker = failure
    await advance(2000)
    expect(expectOld().alert).toContain("Can't reach the checker")

    await openPage("Gate")
    expect(gate.expectCurrent()).toMatchObject({
      unreachable: false,
      rows: [{ left: "18s left" }],
    })
    answers.gate = failure
    await advance(2000)
    expect(gate.expectUnreachableWithRows().banner).toBe("Dec 29, 14:02:19")
    answers.checker = () => reply()
    await openPage("Checker")
    expect(expectCurrent().alert).toBe("")
  })
})
