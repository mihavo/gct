import { act, cleanup, fireEvent, screen } from "@testing-library/react"
import { beforeEach, describe, expect, onTestFinished, test, vi } from "vitest"
import {
  advance,
  followLink,
  goBack,
  hideTab,
  openPage,
  showTab,
} from "./dashboard"
import {
  details,
  expectCurrent,
  expectOld,
  expectUnreachableWithRows,
  failure,
  filterBy,
  filterButton,
  filterButtons,
  filterOf,
  filters,
  focused,
  kindNames,
  kinds,
  mixed,
  mixedInOrder,
  names,
  never,
  openGate,
  readDetails,
  readGate,
  route,
  row,
  showAll,
  square,
  squareButtons,
  type FakeRoute,
  type Filter,
} from "./gate"
import { setTimeZone } from "./reading"
import { clickWithMouse, press } from "./toolbar"

const shownBy: Record<Filter, string[]> = {
  All: mixedInOrder,
  "turned away": ["orders", "payments"],
  testing: ["auth", "search"],
  forwarded: ["billing", "stock"],
}

const some = filters.slice(1)

const noMatch = {
  "turned away": "turning requests away",
  testing: "testing",
  forwarded: "forwarding requests",
} as Record<Filter, string>

beforeEach(() => setTimeZone("UTC"))

function changed(name: string, to: FakeRoute) {
  return mixed.map((other) => (other.name === name ? to : other))
}

const without = (name: string) => mixed.filter((other) => other.name !== name)

const toName = (name: string) => `/gate?route=${encodeURIComponent(name)}`

const listed = () => screen.getByRole("region", { name: "Routes" })

type Gate = Awaited<ReturnType<typeof openGate>>

const waysToGetOld: Record<string, (page: Gate) => Promise<void>> = {
  unreachable: (page) => page.next(failure),
  "from before the tab was hidden": async () => {
    await hideTab()
  },
  "from before another page was open": async (page) => {
    page.prepare(never)
    await openPage("Checker")
    await openPage("Gate")
  },
}

const olds = Object.keys(waysToGetOld)

describe("the counts", () => {
  test("are of all routes, whatever the filter is", async () => {
    await openGate([...mixed, kinds.forwarded("users")])
    const counts = { all: 7, turnedAway: 2, testing: 2, forwarded: 3 }
    expect(expectCurrent().counts).toEqual(counts)
    for (const filter of filters) {
      filterBy(filter)
      expect(expectCurrent()).toMatchObject({
        counts,
        summary: "2 of 7 routes are turning requests away",
      })
    }
  })

  test.each([
    ["forwarded", "forwarded"],
    ["forwarded after failures", "forwarded"],
    ["forwarded with unknown health", "forwarded"],
    ["forwarded without a target", "forwarded"],
    ["unhealthy", "turned away"],
    ["unhealthy with an open breaker", "turned away"],
    ["unhealthy with a half-open breaker", "turned away"],
    ["breaker open", "turned away"],
    ["testing", "testing"],
    ["ready to test", "testing"],
  ] as const)("have a route that is %s as %s", async (kind, filter) => {
    await openGate([kinds[kind]("a")])
    const none = { turnedAway: 0, testing: 0, forwarded: 0 }
    const key = filter === "turned away" ? "turnedAway" : filter
    expect(expectCurrent().counts).toEqual({ all: 1, ...none, [key]: 1 })
    for (const other of some) {
      filterBy(other)
      expect(names()).toEqual(other === filter ? ["a"] : [])
      expect(expectCurrent().selected).toBe("a")
    }
  })

  test.each(filters)(
    "follow every answer with the filter %s",
    async (filter) => {
      const { next } = await openGate()
      filterBy(filter)
      await next([
        kinds.forwarded("auth"),
        kinds["ready to test"]("new"),
        kinds.testing("search"),
        kinds.unhealthy("stock"),
        kinds["breaker open"]("users"),
        kinds.unhealthy("zeta"),
      ])
      expect(expectCurrent()).toMatchObject({
        filter,
        summary: "3 of 6 routes are turning requests away",
        counts: { all: 6, turnedAway: 3, testing: 2, forwarded: 1 },
      })
    }
  )

  test("aren't there for an answer without routes", async () => {
    const { next } = await openGate([])
    expect(readGate()).toMatchObject({ summary: "No routes", rows: [] })
    expect(filterButtons()).toEqual([])
    await next(mixed)
    expect(expectCurrent()).toMatchObject({ filter: "All", selected: "auth" })
  })
})

describe("a filter", () => {
  const steps = filters.flatMap((from) => filters.map((to) => [from, to]))

  test.each(steps)("shows its routes after %s, then %s", async (from, to) => {
    await openGate()
    expect(expectCurrent().filter).toBe("All")
    if (from !== "All") {
      filterBy(from)
    }
    expect(names()).toEqual(shownBy[from])
    clickWithMouse(filterButton(to))
    const then = from === to ? "All" : to
    expect(expectCurrent().filter).toBe(then)
    expect(names()).toEqual(shownBy[then])
  })

  test("keeps the titles of the groups that it shows", async () => {
    const page = await openGate()
    const titles = () => readGate().groups.map(({ title }) => title)
    const expected = {
      "turned away": ["Needs attention", "Needed attention"],
      testing: ["Needs attention", "Needed attention"],
      forwarded: ["Forwarding", "Were forwarding"],
    }
    for (const filter of ["turned away", "testing", "forwarded"] as const) {
      filterBy(filter)
      expect(titles()).toEqual([expected[filter][0]])
      await page.next(failure)
      expect(titles()).toEqual([expected[filter][1]])
      await page.next(mixed)
    }
  })

  test.each(olds.flatMap((how) => filters.map((filter) => [filter, how])))(
    "%s stays on, with the counts of the last answer, while the data is %s",
    async (filter, how) => {
      const page = await openGate([...mixed, kinds.testing("a")])
      if (filter !== "All") {
        filterBy(filter as Filter)
      }
      const visible = () =>
        filterButtons().map((button) => {
          const copy = button.cloneNode(true) as Element
          copy.querySelectorAll(".sr-only").forEach((part) => part.remove())
          return copy.textContent
        })
      const said = ["7 All", "2 turned away", "3 testing", "2 forwarded"]
      const before = expectCurrent()
      expect(visible()).toEqual(said)
      expect(filterButtons().map((one) => one.textContent)).toEqual(said)

      await waysToGetOld[how](page)
      const old = expectOld()
      expect(old).toMatchObject({ filter, counts: before.counts })
      expect(old.summary).toBe("2 of 7 routes were turning requests away")
      expect(old.rows.map(({ name }) => name)).toEqual(
        before.rows.map(({ name }) => name)
      )
      expect(visible()).toEqual(said)
      expect(filterButtons().map((one) => one.textContent)).toEqual([
        "7 All",
        "2 were turned away",
        "3 were testing",
        "2 were forwarded",
      ])

      page.prepare([...mixed, kinds.testing("a")])
      await showTab()
      await advance(2000)
      expect(expectCurrent()).toMatchObject({ filter, counts: before.counts })
    }
  )

  test.each(olds)("can be changed while the data is %s", async (how) => {
    const page = await openGate()
    await waysToGetOld[how](page)
    for (const filter of [...some, "All" as const]) {
      filterBy(filter)
      expect(expectOld().rows.map(({ name }) => name)).toEqual(shownBy[filter])
    }
    filterBy("testing")
    page.prepare(mixed)
    await showTab()
    await advance(2000)
    expect(expectCurrent().filter).toBe("testing")
    expect(names()).toEqual(shownBy.testing)
  })

  test("says one route was, not were", async () => {
    const { next } = await openGate([kinds.unhealthy("a"), route("b")])
    await next(failure)
    expect(filterButtons().map((button) => button.textContent)).toEqual([
      "2 All",
      "1 was turned away",
      "0 were testing",
      "1 was forwarded",
    ])
  })

  test.each(some)(
    "%s survives answers without routes and a gate that is gone",
    async (filter) => {
      const { next } = await openGate()
      filterBy(filter)
      await next([])
      expect(readGate()).toMatchObject({ summary: "No routes", rows: [] })
      await next(failure)
      expect(readGate()).toMatchObject({ unreachable: true, rows: [] })
      await next(mixed)
      expect(expectCurrent()).toMatchObject({ filter, selected: "auth" })
      expect(names()).toEqual(shownBy[filter])
    }
  )

  test("lets routes enter and leave as their handling changes", async () => {
    const { next } = await openGate()
    for (const filter of some) {
      filterBy(filter)
      for (const kind of kindNames) {
        const moving = kinds[kind]("moving")
        await next([...mixed, moving])
        const enters = {
          "turned away": moving.handling === "turned_away",
          testing: ["testing", "ready_to_test"].includes(moving.handling),
          forwarded: moving.handling === "forwarded",
        }[filter as string]
        expect(expectCurrent().filter).toBe(filter)
        expect(names()).toEqual(
          enters
            ? [...shownBy[filter], "moving"].toSorted()
            : shownBy[filter]
        )
      }
    }
  })

  test("scrolls the list to its top, and an answer doesn't", async () => {
    const { next } = await openGate()
    for (const filter of [...some, "All" as const]) {
      listed().scrollTop = 70
      await next(mixed.toReversed())
      await next([...mixed, route("one more")])
      await next(failure)
      expect(listed().scrollTop).toBe(70)
      filterBy(filter)
      expect(listed().scrollTop).toBe(0)
    }
  })

  test("asks the gate for nothing", async () => {
    const page = await openGate()
    const { length } = page.asked
    filters.toReversed().forEach(filterBy)
    squareButtons().forEach(clickWithMouse)
    await advance(0)
    expect(page.asked).toHaveLength(length)
  })
})

describe("a filter without matches", () => {
  test.each(some)("says so for %s and leads back to All", async (filter) => {
    const kind = filter === "forwarded" ? "unhealthy" : "forwarded"
    const page = await openGate([kinds[kind]("a"), kinds[kind]("b")])
    filterBy(filter)
    expect(expectCurrent()).toMatchObject({ rows: [], selected: "a" })
    screen.getByText(`No routes are ${noMatch[filter]}`)
    await page.next(failure)
    expectUnreachableWithRowsHidden()
    screen.getByText(`No routes were ${noMatch[filter]}`)
    fireEvent.click(showAll())
    expect(expectOld().filter).toBe("All")
    expect(names()).toEqual(["a", "b"])
  })

  function expectUnreachableWithRowsHidden() {
    expect(expectUnreachableWithRows()).toMatchObject({ rows: [], groups: [] })
  }

  test("appears when the last one changes and goes when one is back", async () => {
    const others = [route("a"), route("b")]
    const { next } = await openGate([...others, kinds.testing("c")])
    filterBy("testing")
    for (let turn = 0; turn < 3; turn++) {
      await next([...others, kinds["breaker open"]("c")])
      expect(expectCurrent()).toMatchObject({
        filter: "testing",
        rows: [],
        selected: "c",
      })
      await next([...others, kinds["ready to test"]("c")])
      expect(names()).toEqual(["c"])
      expect(expectCurrent().filter).toBe("testing")
    }
  })
})

describe("the filter and other pages", () => {
  test("is kept while another page is open, also as the routes change", async () => {
    const page = await openGate()
    clickWithMouse(row("stock"))
    filterBy("testing")
    await openPage("Checker")
    page.prepare(changed("stock", kinds.testing("stock")))
    await openPage("Gate")
    expect(expectCurrent()).toMatchObject({
      filter: "testing",
      selected: "stock",
    })
    expect(names()).toEqual(["auth", "search", "stock"])
    await openPage("Checker")
    await goBack()
    expect(expectCurrent().filter).toBe("testing")
  })

  test.each(mixedInOrder)(
    "stays on when the address names %s",
    async (name) => {
      const page = await openGate()
      for (const filter of filters) {
        filterBy(filter)
        await openPage("Checker")
        page.prepare(never)
        await followLink(toName(name))
        expect(expectOld()).toMatchObject({ filter, selected: name })
        await page.next(mixed.toReversed())
        expect(expectCurrent()).toMatchObject({ filter, selected: name })
        expect(names()).toEqual(shownBy[filter])
      }
    }
  )

  test("stays on when a link is followed on the page itself", async () => {
    await openGate()
    filterBy("forwarded")
    await followLink(toName("payments"))
    expect(expectCurrent()).toMatchObject({
      filter: "forwarded",
      selected: "payments",
    })
  })

  test("stays on when the address names a route that isn't there", async () => {
    const page = await openGate()
    clickWithMouse(row("stock"))
    filterBy("forwarded")
    await openPage("Checker")
    await followLink(toName("new"))
    expect(expectCurrent()).toMatchObject({
      filter: "forwarded",
      selected: "auth",
    })
    await page.next([...mixed, route("new")])
    expect(expectCurrent().selected).toBe("auth")
  })

  test("is forgotten by a reload", async () => {
    await openGate(mixed, { address: toName("stock") })
    filterBy("testing")
    cleanup()
    await openGate(mixed, { address: toName("stock") })
    expect(expectCurrent()).toMatchObject({ filter: "All", selected: "stock" })
  })
})

describe("the selected route", () => {
  test("isn't changed by any filter", async () => {
    await openGate()
    for (const name of mixedInOrder) {
      filterBy("All")
      clickWithMouse(row(name))
      const shown = readDetails()
      for (const filter of [...some, "All" as const, ...filters]) {
        filterBy(filter)
        expect(expectCurrent().selected).toBe(name)
        expect(readDetails()).toEqual(shown)
      }
    }
  })

  test("keeps its details up to date while a filter hides it", async () => {
    const { next } = await openGate()
    clickWithMouse(row("stock"))
    filterBy("turned away")
    const panel = details()
    expect(readDetails()).toMatchObject({ name: "stock", handling: "Forwarded" })
    await next(changed("stock", kinds["ready to test"]("stock")))
    expect(readDetails()!.handling).toBe("Ready to test")
    expect(expectCurrent().selected).toBe("stock")
    await next(failure)
    expect(readDetails()!.handling).toBe("Was ready to test")
    expect(expectOld().selected).toBe("stock")
    await next(changed("stock", kinds["breaker open"]("stock")))
    expect(names()).toEqual(["orders", "payments", "stock"])
    expect(readDetails()!.handling).toBe("Turned away: breaker open")
    expect(details()).toBe(panel)
  })

  test("counts down in the details while a filter hides it", async () => {
    await openGate()
    clickWithMouse(row("payments"))
    filterBy("forwarded")
    expect(readDetails()!.box.value).toEqual(["18s left"])
    await advance(1000)
    expect(readDetails()!.box.value).toEqual(["17s left"])
    expectCurrent()
  })

  test("gives way to the first of all routes when it's removed while hidden", async () => {
    const { next } = await openGate()
    clickWithMouse(row("search"))
    filterBy("forwarded")
    await next(without("search"))
    expect(expectCurrent()).toMatchObject({
      filter: "forwarded",
      selected: "auth",
    })
    expect(names()).toEqual(shownBy.forwarded)
    await next(mixed)
    expect(expectCurrent().selected).toBe("auth")
  })
})

describe("the focus and a filter", () => {
  const many = Array.from({ length: 8 }, (_, index) =>
    kinds.testing(`r-${index}`)
  )

  const forwardedNow = (...indexes: number[]) =>
    many.map((other, index) =>
      indexes.includes(index) ? route(other.name) : other
    )

  async function openMany(selected: string, focus: string) {
    const page = await openGate(many)
    clickWithMouse(row(selected))
    filterBy("testing")
    act(() => row(focus).focus())
    return page
  }

  test.each<[string, number[], string]>([
    ["the next row", [3], "r-4"],
    ["the next row that is left", [3, 4, 5], "r-6"],
    ["the row before it at the end", [3, 4, 5, 6, 7], "r-2"],
    ["the only row left", [0, 2, 3, 4, 5, 6, 7], "r-1"],
  ])("goes to %s when the selected row leaves", async (_, gone, then) => {
    const { next } = await openMany("r-3", "r-3")
    await next(forwardedNow(...gone))
    expect(focused()).toBe(then)
    expect(expectCurrent().selected).toBe("r-3")
    press("End")
    expect(focused()).toBe(names().at(-1))
    expect(expectCurrent().selected).toBe(names().at(-1))
  })

  test("goes to the selected row when another one leaves", async () => {
    const { next } = await openMany("r-6", "r-2")
    await next(forwardedNow(2))
    expect([focused(), expectCurrent().selected]).toEqual(["r-6", "r-6"])
  })

  test("stays on a route from testing to ready to test and back", async () => {
    const { next } = await openMany("r-3", "r-3")
    const element = document.activeElement
    for (const kind of ["ready to test", "testing"] as const) {
      await next(
        many.map(({ name }) => (name === "r-3" ? kinds[kind](name) : route(name)))
      )
      expect(document.activeElement).toBe(element)
      expect(names()).toEqual(["r-3"])
    }
  })

  test("goes to 'Show all routes' with the last row, and back", async () => {
    const everyone = many.map((_, index) => index)
    const { next } = await openMany("r-3", "r-5")
    for (let turn = 0; turn < 2; turn++) {
      await next(forwardedNow(...everyone))
      expect(focused()).toBe(showAll())
      expect(expectCurrent().rows).toEqual([])
    }
    await next(forwardedNow(...everyone.slice(1)))
    expect(focused()).toBe("r-0")
    await next(forwardedNow(...everyone))
    await next(failure)
    expect(focused()).toBe(showAll())
    await next(many)
    expect(focused()).toBe("r-3")
    await next(forwardedNow(...everyone))
    fireEvent.click(showAll())
    expect(expectCurrent().filter).toBe("All")
    expect([focused(), readGate().selected]).toEqual(["r-3", "r-3"])
  })

  test("stays on the filter that is clicked, and through answers", async () => {
    const { next } = await openMany("r-3", "r-3")
    for (const filter of ["forwarded", "All", "testing"] as const) {
      filterBy(filter)
      for (const answer of [forwardedNow(3), forwardedNow(0, 1), many]) {
        await next(answer)
        expect(document.activeElement).toBe(filterButton(filter))
      }
      await next(failure)
      expect(document.activeElement).toBe(filterButton(filter))
    }
    clickWithMouse(filterButton("testing"))
    expect(readGate().filter).toBe("All")
    expect(document.activeElement).toBe(filterButton("testing"))
  })

  test("doesn't get lost when 'Show all' and an answer come together", async () => {
    const page = await openGate(mixed.map(({ name }) => route(name)))
    filterBy("testing")
    act(() => showAll().focus())
    page.prepare(without("auth"))
    await act(async () => {
      fireEvent.click(showAll())
      await vi.advanceTimersByTimeAsync(2000)
    })
    const { filter, selected } = expectCurrent()
    expect(filter).toBe("All")
    expect(focused()).toBe(selected)
  })

  test("is scrolled to when the list grows a line of squares", async () => {
    const forty = Array.from({ length: 40 }, (_, index) => route(`r-${index}`))
    const { next } = await openGate(forty)
    filterBy("forwarded")
    act(() => row("r-39").focus())
    const scroll = vi.spyOn(Element.prototype, "scrollIntoView")
    onTestFinished(() => scroll.mockRestore())
    await next([...forty])
    expect(scroll).not.toHaveBeenCalled()
    await next([...forty, kinds.unhealthy("zz")])
    expect(focused()).toBe("r-39")
    expect(scroll.mock.contexts).toEqual([row("r-39")])
  })

  test("goes through the filtered rows only, by keyboard", async () => {
    await openGate()
    filterBy("testing")
    act(() => row("auth").focus())
    for (const [key, name] of [
      ["ArrowDown", "search"],
      ["ArrowDown", "search"],
      ["Home", "auth"],
      ["End", "search"],
      ["ArrowUp", "auth"],
      ["ArrowUp", "auth"],
    ]) {
      press(key)
      expect([focused(), expectCurrent().selected]).toEqual([name, name])
    }
  })
})

describe("a long session", () => {
  function randomFrom(seed: number) {
    let state = seed * 7919
    return (below: number) => {
      state = (state * 1103515245 + 12345) % 2147483648
      return Math.floor((state / 2147483648) * below)
    }
  }

  const pool = ["r-10", "r-2", "Beta", "alpha", "r-1", "zeta", "\u00e4pfel"]
  const byName = ["alpha", "\u00e4pfel", "Beta", "r-1", "r-2", "r-10", "zeta"]

  const handlingText = ({ handling, reason }: FakeRoute) =>
    ({
      forwarded: "Forwarded",
      turned_away: `Turned away: ${reason === "breaker_open" ? "breaker open" : reason}`,
      testing: "Testing",
      ready_to_test: "Ready to test",
    })[handling]!

  function expectedPage(routes: FakeRoute[], filter: Filter) {
    const squares = byName
      .flatMap((name) => routes.filter((other) => other.name === name))
      .map((other) => ({ name: other.name, handling: handlingText(other) }))
    const count = (some: Filter) =>
      squares.filter(({ handling }) => filterOf(handling) === some).length
    const calm = squares.filter(({ handling }) => handling === "Forwarded")
    const urgent = squares.filter(({ handling }) => handling !== "Forwarded")
    const order = [...urgent, ...calm]
    return {
      squares,
      counts: {
        all: routes.length,
        turnedAway: count("turned away"),
        testing: count("testing"),
        forwarded: count("forwarded"),
      },
      first: order[0]?.name,
      shown: order
        .filter(
          ({ handling }) => filter === "All" || filterOf(handling) === filter
        )
        .map(({ name }) => name),
    }
  }

  test.each(Array.from({ length: 24 }, (_, index) => index + 1))(
    "shows what the gate said, seed %i",
    async (seed) => {
      const random = randomFrom(seed)
      const answer = () =>
        random(12) === 0
          ? []
          : pool
              .filter(() => random(5) > 0)
              .map((name) => kinds[kindNames[random(kindNames.length)]](name))
      let routes = [kinds.forwarded("zeta"), kinds.testing("r-10")]
      let filter: Filter = "All"
      let selected: string | undefined = "r-10"
      let failing = false
      const page = await openGate(routes)

      for (let step = 0; step < 35; step++) {
        const { shown } = expectedPage(routes, filter)
        const names = routes.map(({ name }) => name)
        const before = focused()
        const wasInList =
          routes.length > 0 && listed().contains(document.activeElement)
        const action = random(9)
        if (action < 3) {
          failing = action === 0
          if (!failing) {
            routes = answer()
          }
          await page.next(failing ? failure : routes)
          if (!routes.some(({ name }) => name === selected)) {
            selected = expectedPage(routes, filter).first
          }
          const now = expectedPage(routes, filter).shown
          if (wasInList && routes.length > 0) {
            expect(listed().contains(document.activeElement)).toBe(true)
            if (typeof before === "string" && now.includes(before)) {
              expect(focused()).toBe(before)
            }
          }
        } else if (action === 3) {
          await openPage("Checker")
          const name = pool[random(pool.length)]
          if (random(2) === 0 || (failing && !names.includes(name))) {
            await openPage("Gate")
          } else {
            await followLink(toName(name))
            selected = names.includes(name)
              ? name
              : expectedPage(routes, filter).first
          }
        } else if (routes.length === 0) {
          await advance(100)
        } else if (action < 6) {
          const next = filters[random(4)]
          clickWithMouse(filterButton(next))
          filter = next === filter ? "All" : next
        } else if (action === 6) {
          selected = names[random(names.length)]
          clickWithMouse(square(selected))
          if (shown.includes(selected)) {
            expect(focused()).toBe(selected)
          } else {
            expect(focused()).toBe(before)
          }
        } else if (shown.length === 0) {
          clickWithMouse(showAll())
          filter = "All"
          expect(focused()).toBe(selected)
        } else {
          selected = shown[random(shown.length)]
          clickWithMouse(row(selected))
          const key = random(2) === 0 ? "ArrowDown" : "ArrowUp"
          press(key)
          const to = shown.indexOf(selected) + (key === "ArrowDown" ? 1 : -1)
          selected = shown[Math.max(0, Math.min(to, shown.length - 1))]
          expect(focused()).toBe(selected)
        }

        if (routes.length === 0) {
          expect(readGate()).toMatchObject({ rows: [], unreachable: failing })
          continue
        }
        const expected = expectedPage(routes, filter)
        const read = failing ? expectUnreachableWithRows() : expectCurrent()
        expect(read).toMatchObject({
          filter,
          selected,
          counts: expected.counts,
          squares: expected.squares,
        })
        expect(read.rows.map(({ name }) => name)).toEqual(expected.shown)
      }
    }
  )
})
