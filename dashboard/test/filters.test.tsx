import { act, fireEvent, screen } from "@testing-library/react"
import { beforeEach, describe, expect, onTestFinished, test, vi } from "vitest"
import { advance } from "./dashboard"
import {
  expectCurrent,
  expectOld,
  filterButtons,
  readPage,
  readPanel,
  reply,
  setTimeZone,
  squareButtons,
  type Row,
} from "./reading"
import {
  clickWithMouse,
  failure,
  filterBy,
  filterButton,
  filters,
  focused,
  healths,
  kindNames,
  kinds,
  mixed,
  names,
  openTargets,
  press,
  row,
  showAll,
  shownBy,
  square,
  tabStop,
  target,
  type Filter,
} from "./toolbar"

const oldStates = ["stale", "unreachable", "hidden"]

const failures = ["FAIL", "TIMEOUT", "UNREACHABLE", "INVALID", "ERROR"]

beforeEach(() => setTimeZone("UTC"))

function without(...gone: string[]) {
  return mixed.filter(({ name }) => !gone.includes(name))
}

function changed(name: string, to: Row) {
  return mixed.map((other) => (other.name === name ? to : other))
}

function link() {
  return screen.getByRole("link", { name: "Checker" })
}

describe("the counts", () => {
  test("are of all targets, whatever the filter is", async () => {
    await openTargets([...mixed, target("users")])
    const counts = { all: 7, unhealthy: 2, unknown: 2, healthy: 3 }
    expect(readPage().counts).toEqual(counts)
    for (const filter of filters) {
      filterBy(filter)
      expect(readPage().counts).toEqual(counts)
    }
  })

  test.each(failures)(
    "have a target that is healthy after %s as healthy",
    async (result) => {
      await openTargets([
        target("a", "healthy", result),
        target("b", "unhealthy", result),
      ])
      expect(readPage()).toMatchObject({
        summary: "1 of 2 targets unhealthy",
        counts: { all: 2, unhealthy: 1, unknown: 0, healthy: 1 },
      })
      expect(square("a").title).toBe("a, healthy")
      filterBy("healthy")
      expect(names()).toEqual(["a"])
      filterBy("unhealthy")
      expect(names()).toEqual(["b"])
    }
  )

  test.each(filters)(
    "follow every answer with the filter %s",
    async (filter) => {
      const { next } = await openTargets(mixed)
      filterBy(filter)
      await next([
        target("auth"),
        target("carts", "unhealthy", "FAIL"),
        target("new", "unknown", "PENDING"),
        target("stock", "unhealthy", "ERROR"),
        target("users", "unhealthy", "ERROR"),
      ])
      expect(readPage()).toMatchObject({
        filter,
        summary: "3 of 5 targets unhealthy",
        counts: { all: 5, unhealthy: 3, unknown: 1, healthy: 1 },
      })
    }
  )

  test("are zero when there are no targets", async () => {
    const { next } = await openTargets([])
    const none = { all: 0, unhealthy: 0, unknown: 0, healthy: 0 }
    expect(readPage()).toMatchObject({ filter: "All", counts: none, rows: [] })
    for (const filter of filters) {
      filterBy(filter)
      expect(readPage()).toMatchObject({ counts: none, rows: [], groups: [] })
    }
    await next(mixed)
    expect(names()).toEqual(shownBy.healthy)
  })
})

describe("a filter", () => {
  const steps = filters.flatMap((from) => filters.map((to) => [from, to]))

  test.each(steps)("shows its targets after %s, then %s", async (from, to) => {
    await openTargets(mixed)
    expect(readPage().filter).toBe("All")
    if (from !== "All") {
      filterBy(from)
    }
    expect(names()).toEqual(shownBy[from])
    clickWithMouse(filterButton(to))
    const then = from === to ? "All" : to
    expect(readPage().filter).toBe(then)
    expect(names()).toEqual(shownBy[then])
  })

  test("keeps the groups and their order", async () => {
    await openTargets(mixed)
    const all = readPage()
    expect(all.groups).toEqual(["Needs attention", "Not probed yet", "Healthy"])
    filterBy("unhealthy")
    expect(readPage().groups).toEqual(["Needs attention"])
    filterBy("unknown")
    expect(readPage().groups).toEqual(["Needs attention", "Not probed yet"])
    filterBy("healthy")
    expect(readPage().groups).toEqual(["Healthy"])
    expect(readPage().rows).toEqual(all.rows.slice(4))
  })

  const states = oldStates.flatMap((how) =>
    filters.map((filter) => [filter, how] as const)
  )

  test.each(states)(
    "%s stays on, with the same words, while the results are %s",
    async (filter, how) => {
      const page = await openTargets([...mixed, target("a", "unknown", "ERROR")])
      if (filter !== "All") {
        filterBy(filter)
      }
      const visible = () =>
        filterButtons().map((button) => {
          const copy = button.cloneNode(true) as Element
          copy.querySelectorAll(".sr-only").forEach((part) => part.remove())
          return copy.textContent
        })
      const words = ["7 All", "2 unhealthy", "3 unknown", "2 healthy"]
      expect(visible()).toEqual(words)
      const { rows } = expectCurrent()

      await page.makeOld(how)
      const old = expectOld()
      expect(old.filter).toBe(filter)
      expect(old.rows.map(({ name }) => name)).toEqual(
        rows.map(({ name }) => name)
      )
      expect(visible()).toEqual(words)
      expect(filterButtons().map((button) => button.textContent)).toEqual([
        "7 All",
        "2 were unhealthy",
        "3 were unknown",
        "2 were healthy",
      ])

      await page.makeCurrent()
      expect(expectCurrent()).toMatchObject({ filter, rows })
      expect(filterButtons().map((button) => button.textContent)).toEqual(words)
    }
  )

  test.each(oldStates)("can be changed while results are %s", async (how) => {
    const page = await openTargets(mixed)
    await page.makeOld(how)
    for (const filter of [...filters.slice(1), "All" as const]) {
      filterBy(filter)
      expect(expectOld().rows.map(({ name }) => name)).toEqual(shownBy[filter])
    }
    filterBy("unhealthy")
    await page.makeCurrent()
    expect(expectCurrent().filter).toBe("unhealthy")
    expect(names()).toEqual(shownBy.unhealthy)
  })

  test("says one target was, not were", async () => {
    const page = await openTargets([
      target("a", "unhealthy", "FAIL"),
      target("b"),
    ])
    await page.makeOld("stale")
    expect(filterButtons().map((button) => button.textContent)).toEqual([
      "2 All",
      "1 was unhealthy",
      "0 were unknown",
      "1 was healthy",
    ])
  })

  test("stays on through an answer without targets", async () => {
    const { next } = await openTargets(mixed)
    filterBy("unknown")
    await next([])
    expect(readPage()).toMatchObject({ filter: "unknown", rows: [] })
    expect(document.body.textContent).not.toMatch(/No unknown targets/)
    await next(mixed)
    expect(readPage().filter).toBe("unknown")
    expect(names()).toEqual(shownBy.unknown)
  })

  test("works before the first results", async () => {
    const pending = mixed.map(({ name }) => kinds["not probed yet"](name))
    const { next } = await openTargets(pending)
    expect(readPage().counts).toMatchObject({ unknown: 6, healthy: 0 })
    filterBy("healthy")
    expect(readPage()).toMatchObject({ rows: [], selected: "auth" })
    for (const stale of [true, false]) {
      await next(pending, { stale })
      expect(filterButtons()[2].textContent).toBe("6 unknown")
      expect(readPage().summary).toContain("No results yet")
    }
    await next(mixed)
    expect(names()).toEqual(shownBy.healthy)
  })

  test.each(healths)("lets targets enter and leave %s", async (health) => {
    const others = kindNames
      .filter((kind) => !kinds[kind]("").health.startsWith(health))
      .map((kind) => kinds[kind]("moving"))
    const { next } = await openTargets([...mixed, others[0]])
    filterBy(health)
    for (const other of others) {
      await next([...mixed, kinds[health]("moving")])
      expect(names().toSorted()).toEqual(
        [...shownBy[health], "moving"].toSorted()
      )
      await next([...mixed, other])
      expect(names()).toEqual(shownBy[health])
    }
    await next([...mixed, kinds[health]("moving")])
    await next(mixed)
    expect(names()).toEqual(shownBy[health])
  })

  test("scrolls the list to its top, and an answer doesn't", async () => {
    const { next } = await openTargets(mixed)
    const list = screen.getByRole("region", { name: "Targets" })
    for (const filter of [...filters.slice(1), "All" as const]) {
      list.scrollTop = 70
      await next(mixed.toReversed())
      await next([...mixed, target("one more")])
      await next(mixed, { stale: true })
      expect(list.scrollTop).toBe(70)
      filterBy(filter)
      expect(list.scrollTop).toBe(0)
    }
  })
})

describe("a filter without matches", () => {
  const healthy = [target("a"), target("b")]

  test.each(healths)("says so for %s and leads back to All", async (health) => {
    const other = health === "healthy" ? "unhealthy" : "healthy"
    await openTargets([kinds[other]("a"), kinds[other]("b")])
    filterBy(health)
    expect(readPage()).toMatchObject({ rows: [], groups: [], selected: "a" })
    screen.getByText(`No ${health} targets`)
    fireEvent.click(showAll())
    expect(readPage().filter).toBe("All")
    expect(names()).toEqual(["a", "b"])
  })

  test("appears when the last one recovers and goes when one is back", async () => {
    const { next } = await openTargets([...healthy, kinds.unhealthy("c")])
    filterBy("unhealthy")
    expect(names()).toEqual(["c"])
    for (let turn = 0; turn < 3; turn++) {
      await next([...healthy, target("c")])
      expect(readPage()).toMatchObject({ rows: [], selected: "c" })
      screen.getByText("No unhealthy targets")
      await next([...healthy, kinds.unhealthy("c")])
      expect(names()).toEqual(["c"])
      expect(readPage().filter).toBe("unhealthy")
    }
  })

  test.each(oldStates)("is in the past when results are %s", async (how) => {
    const page = await openTargets(healthy)
    filterBy("unhealthy")
    expect(expectCurrent().rows).toEqual([])
    await page.makeOld(how)
    expect(expectOld().rows).toEqual([])
    screen.getByText("No targets were unhealthy")
    fireEvent.click(showAll())
    expect(expectOld().filter).toBe("All")
    expect(names()).toEqual(["a", "b"])
    await page.makeCurrent()
    expectCurrent()
  })
})

describe("the selected target", () => {
  test("isn't changed by any filter", async () => {
    await openTargets(mixed)
    for (const name of shownBy.All) {
      filterBy("All")
      fireEvent.click(row(name))
      for (const filter of [...filters.slice(1), "All" as const, ...filters]) {
        filterBy(filter)
        expect(readPage().selected).toBe(name)
      }
    }
  })

  test("keeps its details up to date while it's hidden", async () => {
    const { next } = await openTargets(mixed)
    fireEvent.click(row("stock"))
    filterBy("unhealthy")
    const panel = screen.getByRole("region", { name: "Selected target" })
    expect(readPanel()).toEqual({
      name: "stock",
      details: {
        Status: ["healthy", "OK"],
        "Failed in a row": ["0 of 2"],
        Received: ["200"],
        Duration: ["7ms"],
        Age: ["2s ago"],
      },
    })
    await next(
      changed("stock", {
        ...target("stock", "healthy", "FAIL"),
        status: 503,
        duration_ms: 1500,
        probed_at: "2026-12-28T14:02:05Z",
      })
    )
    const details = {
      Status: ["healthy", "FAIL"],
      "Failed in a row": ["1 of 2"],
      Received: ["503"],
      Duration: ["1.5s"],
      Age: ["4s ago"],
    }
    expect(readPanel()).toEqual({ name: "stock", details })
    await advance(1000)
    expect(readPanel()!.details.Age).toEqual(["5s ago"])
    await next(failure)
    expect(readPanel()!.details).toMatchObject({
      Status: ["was healthy", "FAIL"],
      "Probed at": ["14:02:05"],
    })
    expect(readPage().selected).toBe("stock")
    expect(screen.getByRole("region", { name: "Selected target" })).toBe(panel)
  })

  test("enters and leaves the list without being changed", async () => {
    const { next } = await openTargets(mixed)
    filterBy("unhealthy")
    fireEvent.click(row("carts"))
    await next(changed("carts", target("carts")))
    expect(names()).toEqual(["auth"])
    expect(readPage().selected).toBe("carts")
    await next(changed("carts", target("carts", "unknown", "ERROR")))
    expect(readPage().selected).toBe("carts")
    await next(mixed)
    expect(names()).toEqual(["auth", "carts"])
    expect(readPage().selected).toBe("carts")
  })

  test("gives way to the first of all targets when it's removed while hidden", async () => {
    const { next } = await openTargets(mixed)
    fireEvent.click(row("fraud"))
    filterBy("healthy")
    await next(without("fraud"))
    expect(readPage()).toMatchObject({ filter: "healthy", selected: "auth" })
    expect(names()).toEqual(shownBy.healthy)
    await next(mixed)
    expect(readPage().selected).toBe("auth")
  })

  test("is the first of all targets when the filter was on without any", async () => {
    const { next } = await openTargets([])
    filterBy("healthy")
    await next(mixed)
    expect(readPage()).toMatchObject({ filter: "healthy", selected: "auth" })
  })
})

describe("the Tab stop", () => {
  test("is the first row when the filter hides the selected one", async () => {
    await openTargets(mixed)
    for (const filter of ["unknown", "healthy"] as const) {
      filterBy(filter)
      expect(tabStop()).toBe(shownBy[filter][0])
    }
    filterBy("unhealthy")
    expect(tabStop()).toBe("auth")
  })

  test("stays on the row that had the focus last", async () => {
    const { next } = await openTargets(mixed)
    filterBy("healthy")
    act(() => row("stock").focus())
    expect(tabStop()).toBe("stock")
    act(() => link().focus())
    expect(tabStop()).toBe("stock")
    await next(mixed.toReversed())
    expect(tabStop()).toBe("stock")
    await next(without("stock"))
    expect(tabStop()).toBe("email")
    expect(document.activeElement).toBe(link())
  })

  test("is the selected row again when that is shown", async () => {
    const { next } = await openTargets(mixed)
    filterBy("healthy")
    act(() => row("stock").focus())
    await next(changed("auth", target("auth")))
    expect(names()).toEqual(["email", "auth", "stock"])
    expect(tabStop()).toBe("auth")
    expect(focused()).toBe("stock")
  })
})

describe("the focus", () => {
  const many = Array.from({ length: 8 }, (_, index) =>
    kinds.unhealthy(`t-${index}`)
  )

  function recovered(...indexes: number[]) {
    return many.map((other, index) =>
      indexes.includes(index) ? target(other.name) : other
    )
  }

  async function openMany(selected: string, focus: string) {
    const page = await openTargets(many)
    fireEvent.click(row(selected))
    filterBy("unhealthy")
    act(() => row(focus).focus())
    expect(focused()).toBe(focus)
    return page
  }

  const leaving: [string, number[], string][] = [
    ["the next row", [3], "t-4"],
    ["the next row that is left", [3, 4, 5], "t-6"],
    ["the row before it at the end", [3, 4, 5, 6, 7], "t-2"],
    ["the last row that is left", [1, 2, 3, 4, 5, 6, 7], "t-0"],
    ["the only row left, above", [0, 2, 3, 4, 5, 6, 7], "t-1"],
    ["the only row left, below", [0, 1, 2, 3, 4, 5, 6], "t-7"],
  ]

  test.each(leaving)(
    "of a selected row that leaves goes to %s",
    async (_, gone, then) => {
      const { next } = await openMany("t-3", "t-3")
      await next(recovered(...gone))
      expect(focused()).toBe(then)
      expect(readPage().selected).toBe("t-3")
      expect(tabStop()).toBe(then)
      fireEvent.click(row(then))
      expect(readPage().selected).toBe(then)
    }
  )

  test("goes to the selected row when another row leaves", async () => {
    const { next } = await openMany("t-6", "t-2")
    await next(recovered(2))
    expect([focused(), readPage().selected]).toEqual(["t-6", "t-6"])
  })

  test("goes to a row that is left when its target is removed", async () => {
    const { next } = await openMany("t-3", "t-3")
    await next(many.filter(({ name }) => name !== "t-3"))
    expect(readPage().selected).toBe("t-0")
    expect(focused()).toBe("t-0")

    await next([target("a"), ...recovered(0)])
    expect(readPage().selected).toBe("t-0")
    expect(focused()).toBe("t-1")
    await next([kinds.unhealthy("a"), ...many.slice(4)])
    expect(readPage().selected).toBe("a")
    expect(focused()).toBe("a")
  })

  test("stays on the target when only others leave or enter", async () => {
    const { next } = await openMany("t-0", "t-4")
    const element = document.activeElement
    for (const indexes of [[0], [0, 1, 2, 3], [5, 6, 7], [], [3, 5]]) {
      await next(recovered(...indexes))
      expect(focused()).toBe("t-4")
      expect(document.activeElement).toBe(element)
    }
  })

  test("stays on a target that changes its group inside the filter", async () => {
    const { next } = await openTargets(mixed)
    filterBy("unknown")
    fireEvent.click(row("search"))
    act(() => row("search").focus())
    await next(changed("search", target("search", "unknown", "ERROR")))
    expect(readPage().groups).toEqual(["Needs attention"])
    expect(focused()).toBe("search")
    await next(mixed)
    expect(readPage().groups).toHaveLength(2)
    expect(focused()).toBe("search")
  })

  test("goes to 'Show all targets' with the last row, and back", async () => {
    const everyone = many.map((_, index) => index)
    const { next } = await openMany("t-3", "t-5")
    await next(recovered(...everyone))
    expect(focused()).toBe(showAll())
    await next(recovered(...everyone))
    expect(focused()).toBe(showAll())
    await next(recovered(...everyone.slice(1)))
    expect(focused()).toBe("t-0")
    await next(recovered(...everyone))
    expect(focused()).toBe(showAll())
    await next(many)
    expect(focused()).toBe("t-3")
    await next(recovered(...everyone))
    fireEvent.click(showAll())
    expect(readPage().filter).toBe("All")
    expect([focused(), readPage().selected]).toEqual(["t-3", "t-3"])
  })

  test("survives results getting old on 'Show all targets'", async () => {
    const page = await openTargets([target("a")])
    filterBy("unhealthy")
    act(() => showAll().focus())
    for (const how of oldStates) {
      await page.makeOld(how)
      expect(focused()).toBe(showAll())
      await page.makeCurrent()
      expect(focused()).toBe(showAll())
    }
  })

  test.each(["a filter button", "a link", "the page"])(
    "isn't taken from %s",
    async (where) => {
      const { next } = await openMany("t-3", "t-3")
      const elsewhere = () =>
        where === "a filter button"
          ? filterButton("healthy")
          : where === "a link"
            ? link()
            : document.body
      act(() => {
        const element = document.activeElement as HTMLElement
        element.blur()
        elsewhere().focus()
      })
      const all = many.map((_, index) => index)
      for (const targets of [
        recovered(3),
        recovered(...all),
        many,
        many.slice(4),
        [],
        recovered(...all),
        [],
        many,
      ]) {
        await next(targets)
        expect(document.activeElement).toBe(elsewhere())
      }
      await next(failure)
      expect(document.activeElement).toBe(elsewhere())
    }
  )

  test("stays on the filter that is clicked", async () => {
    await openMany("t-3", "t-3")
    for (const filter of ["healthy", "unknown", "All", "unhealthy"] as const) {
      filterBy(filter)
      expect(document.activeElement).toBe(filterButton(filter))
    }
    clickWithMouse(filterButton("unhealthy"))
    expect(readPage().filter).toBe("All")
    expect(document.activeElement).toBe(filterButton("unhealthy"))
  })

  test("doesn't get lost when 'Show all' and an answer come together", async () => {
    const page = await openTargets(mixed.map(({ name }) => target(name)))
    filterBy("unhealthy")
    act(() => showAll().focus())
    page.prepare(without("auth"))
    await act(async () => {
      fireEvent.click(showAll())
      await vi.advanceTimersByTimeAsync(2000)
    })
    expect(readPage()).toMatchObject({ filter: "All", selected: "carts" })
    expect(focused()).toBe("carts")
  })

  test("doesn't get lost when a filter and an answer come together", async () => {
    const page = await openTargets(mixed)
    fireEvent.click(row("stock"))
    act(() => row("stock").focus())
    page.prepare(without("stock"))
    await act(async () => {
      fireEvent.click(filterButton("healthy"))
      await vi.advanceTimersByTimeAsync(2000)
    })
    expect(readPage()).toMatchObject({ filter: "healthy", selected: "auth" })
    expect(focused()).toBe("email")
  })

  test("is scrolled to after the list goes to its top", async () => {
    await openTargets(mixed)
    fireEvent.click(row("stock"))
    const list = screen.getByRole("region", { name: "Targets" })
    act(() => row("stock").focus())
    const events: [Element, number][] = []
    const spy = vi
      .spyOn(Element.prototype, "scrollIntoView")
      .mockImplementation(function (this: Element) {
        events.push([this, list.scrollTop])
      })
    onTestFinished(() => spy.mockRestore())
    list.scrollTop = 50
    fireEvent.click(filterButton("healthy"))
    expect(focused()).toBe("stock")
    expect(events.length).toBeGreaterThan(0)
    expect(events.at(-1)).toEqual([row("stock"), 0])
  })

  test("scrolls to the focused row when hidden targets make the toolbar taller", async () => {
    const healthy = Array.from({ length: 39 }, (_, index) => target(`t-${index}`))
    const broken = target("zz", "unhealthy", "FAIL")
    const { next } = await openTargets([...healthy, broken])
    filterBy("healthy")
    act(() => row("t-38").focus())

    const scrolledTo: Element[] = []
    const spy = vi
      .spyOn(Element.prototype, "scrollIntoView")
      .mockImplementation(function (this: Element) {
        scrolledTo.push(this)
      })
    onTestFinished(() => spy.mockRestore())
    await next([...healthy, broken])
    expect(scrolledTo).toEqual([])
    await next([...healthy, broken, target("zzz", "unhealthy", "FAIL")])
    expect(document.activeElement).toBe(row("t-38"))
    expect(scrolledTo).toEqual([row("t-38")])
  })
})

describe("the keys", () => {
  test("go through the filtered list only", async () => {
    await openTargets(mixed)
    filterBy("unknown")
    act(() => row("fraud").focus())
    expect(readPage().selected).toBe("auth")
    for (const [key, name] of [
      ["ArrowDown", "search"],
      ["ArrowDown", "search"],
      ["Home", "fraud"],
      ["End", "search"],
      ["ArrowUp", "fraud"],
      ["ArrowUp", "fraud"],
    ]) {
      press(key)
      expect([focused(), readPage().selected]).toEqual([name, name])
    }
  })

  test("do nothing in an empty list", async () => {
    await openTargets([target("a"), target("b")])
    filterBy("unhealthy")
    act(() => showAll().focus())
    for (const key of ["ArrowDown", "ArrowUp", "Home", "End"]) {
      press(key)
      expect(focused()).toBe(showAll())
      expect(readPage()).toMatchObject({ filter: "unhealthy", selected: "a" })
    }
  })

  test("can be held while answers change the filtered list", async () => {
    const all = Array.from({ length: 30 }, (_, index) => `t-${index}`)
    const answer = (turn: number) =>
      all.map((name, index) =>
        (index + turn) % 3 === 0 ? target(name) : kinds.unhealthy(name)
      )
    const { next } = await openTargets(answer(0))
    filterBy("unhealthy")
    act(() => row("t-1").focus())
    for (let turn = 1; turn <= 9; turn++) {
      const before = names()
      const from = before.indexOf(focused() as string)
      act(() => {
        press("ArrowDown", { repeat: true })
        press("ArrowDown", { repeat: true })
      })
      const name = before[Math.min(from + 2, before.length - 1)]
      expect([focused(), readPage().selected]).toEqual([name, name])
      await next(answer(turn))
      const shown = names()
      expect(readPage().selected).toBe(name)
      expect(focused()).toBe(
        shown.includes(name)
          ? name
          : (before.slice(before.indexOf(name)).find((n) => shown.includes(n)) ??
              before.findLast((n) => shown.includes(n)))
      )
    }
  })
})

describe("a long session", () => {
  function randomFrom(seed: number) {
    let state = seed
    return (below: number) => {
      state = (state * 1103515245 + 12345) % 2147483648
      return Math.floor((state / 2147483648) * below)
    }
  }

  test.each(Array.from({ length: 20 }, (_, index) => index + 1))(
    "keeps filter, selection and focus, seed %i",
    async (seed) => {
      const random = randomFrom(seed)
      const pool = Array.from({ length: 7 }, (_, index) => `t-${index}`)
      const some = (least: number) => {
        const list = pool
          .filter(() => random(5) > 0)
          .map((name) => kinds[kindNames[random(5)]](name))
        return list.length < least ? [kinds.unhealthy("t-0")] : list
      }
      const page = await openTargets(some(1))
      let filter: Filter = "All"
      let selected = readPage().selected!

      for (let step = 0; step < 30; step++) {
        const list = screen.getByRole("region", { name: "Targets" })
        const element = document.activeElement!
        const name = focused()
        const wasInList = list.contains(element)
        const action = random(8)
        if (action < 3) {
          await (action === 0
            ? page.makeOld(["stale", "unreachable"][random(2)])
            : page.next(some(1)))
          const { squares, selected: then, rows } = readPage()
          if (squares!.some((other) => other.name === selected)) {
            expect(then).toBe(selected)
          } else {
            selected = then!
            const health = readPanel()!.details.Status[0]
            expect(health.endsWith("unhealthy")).toBe(
              squares!.some((other) => other.health.endsWith("unhealthy"))
            )
          }
          if (!wasInList) {
            expect(document.activeElement).toBe(element)
          } else {
            expect(list.contains(document.activeElement)).toBe(true)
            if (rows.some((other) => other.name === name)) {
              expect(focused()).toBe(name)
            }
          }
        } else if (action === 3) {
          const next: Filter = filters[random(4)]
          clickWithMouse(filterButton(next))
          filter = next === filter ? "All" : next
          expect(document.activeElement).toBe(filterButton(next))
        } else if (action === 4) {
          const buttons = squareButtons()
          const button = buttons[random(buttons.length)]
          selected = readPage().squares![buttons.indexOf(button)].name
          clickWithMouse(button)
          expect(focused()).toBe(
            names().includes(selected) ? selected : (name ?? null)
          )
        } else if (names().length === 0) {
          act(() => showAll().focus())
          if (action === 5) {
            fireEvent.click(showAll())
            filter = "All"
            expect(focused()).toBe(selected)
          }
        } else if (action === 5) {
          selected = names()[random(names().length)]
          clickWithMouse(row(selected))
          expect(focused()).toBe(selected)
        } else if (wasInList) {
          press(["ArrowDown", "ArrowUp", "Home", "End"][random(4)])
          selected = focused() as string
          expect(names()).toContain(selected)
        } else {
          act(() => row(tabStop()!).focus())
        }
        expect(readPage()).toMatchObject({ filter, selected })
      }
    }
  )
})

test("nothing in the toolbar asks the checker for anything", async () => {
  let asked = 0
  const { next } = await openTargets(mixed)
  await next(() => {
    asked++
    return reply({ targets: mixed })
  })
  expect(asked).toBe(1)
  filters.toReversed().forEach(filterBy)
  squareButtons().forEach(clickWithMouse)
  await advance(0)
  expect(asked).toBe(1)
})
