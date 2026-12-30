import { act, screen } from "@testing-library/react"
import { build } from "vite"
import {
  beforeAll,
  beforeEach,
  describe,
  expect,
  onTestFinished,
  test,
  vi,
} from "vitest"
import { hideTab } from "./dashboard"
import {
  expectCurrent,
  expectOld,
  failure,
  filterBy,
  filterButtons,
  filters,
  focused,
  kindNames,
  kinds,
  mixed,
  mixedInOrder,
  names,
  openGate,
  readGate,
  route,
  row,
  showAll,
  square,
  squareButtons,
} from "./gate"
import { setTimeZone } from "./reading"
import { clickWithMouse, press } from "./toolbar"

const byName = ["auth", "billing", "orders", "payments", "search", "stock"]

beforeEach(() => setTimeZone("UTC"))

const squareNames = () => readGate().squares.map(({ name }) => name)

const titles = () => squareButtons().map(({ title }) => title)

describe("the squares", () => {
  test("keep their place by name, whatever the handling is", async () => {
    const { next } = await openGate()
    expect(squareNames()).toEqual(byName)
    const orders = new Set<string>()
    for (let turn = 0; turn < 10; turn++) {
      await next(
        mixed.map(({ name }, index) =>
          kinds[kindNames[(index * turn + turn) % kindNames.length]](name)
        )
      )
      expect(squareNames()).toEqual(byName)
      orders.add(names().join())
    }
    expect(orders.size).toBeGreaterThan(3)
    await next(failure)
    expect(squareNames()).toEqual(byName)
  })

  test("are sorted with English rules and by number", async () => {
    await openGate(
      ["zeta", "api-10", "Beta", "\u00e4pfel", "api-2", "alpha"].map(
        (name, index) => kinds[kindNames[index]](name)
      )
    )
    expect(squareNames()).toEqual([
      "alpha",
      "\u00e4pfel",
      "api-2",
      "api-10",
      "Beta",
      "zeta",
    ])
  })

  test("say the name and the handling, in the past when old", async () => {
    const { next } = await openGate()
    expect(titles()).toEqual([
      "auth, ready to test",
      "billing, forwarded",
      "orders, turned away: unhealthy",
      "payments, turned away: breaker open",
      "search, testing",
      "stock, forwarded",
    ])
    await next(failure)
    expect(titles()).toEqual([
      "auth, was ready to test",
      "billing, was forwarded",
      "orders, was turned away: unhealthy",
      "payments, was turned away: breaker open",
      "search, was testing",
      "stock, was forwarded",
    ])
  })

  test.each([
    [1, 1],
    [2, 2],
    [12, 2],
    [13, 3],
    [40, 3],
    [41, 4],
    [128, 4],
    [129, 5],
  ])("are one for each of %i routes", async (count, lines) => {
    const routes = Array.from({ length: count }, (_, index) =>
      kinds[kindNames[index % kindNames.length]](`svc-${index}`)
    )
    await openGate(routes.toReversed())
    expect(squareNames()).toEqual(routes.map(({ name }) => name))
    const grid = squareButtons()[0].parentElement!
    expect(grid.style.gridTemplateRows).toBe(`repeat(${lines}, 12px)`)
    filterBy("testing")
    expect(squareButtons()).toHaveLength(count)
    expect(squareButtons()[0].parentElement!.style.gridTemplateRows).toBe(
      `repeat(${lines}, 12px)`
    )
  })

  test("are skipped by the keyboard and by screen readers", async () => {
    const { next } = await openGate()
    const check = () => {
      expect(squareButtons()).toHaveLength(6)
      expect(squareButtons().filter(({ tabIndex }) => tabIndex >= 0)).toEqual([])
      const heard: HTMLElement[] = screen.getAllByRole("button")
      expect(squareButtons().filter((one) => heard.includes(one))).toEqual([])
    }
    check()
    clickWithMouse(square("stock"))
    check()
    filterBy("testing")
    check()
    await next(failure)
    check()
  })
})

describe("a click on a square", () => {
  test.each(byName)("selects %s and moves to its row", async (name) => {
    await openGate()
    const scroll = vi.spyOn(Element.prototype, "scrollIntoView")
    onTestFinished(() => scroll.mockRestore())
    clickWithMouse(square(name))
    expect(scroll.mock.contexts).toContain(row(name))
    expect([focused(), expectCurrent().selected]).toEqual([name, name])
    press("ArrowDown")
    const following = mixedInOrder[Math.min(mixedInOrder.indexOf(name) + 1, 5)]
    expect([focused(), expectCurrent().selected]).toEqual([following, following])
  })

  test("of a hidden route changes only the selection", async () => {
    const { next } = await openGate()
    filterBy("turned away")
    const before = document.activeElement
    clickWithMouse(square("stock"))
    expect(expectCurrent()).toMatchObject({
      filter: "turned away",
      selected: "stock",
    })
    expect(names()).toEqual(["orders", "payments"])
    expect(document.activeElement).toBe(before)
    act(() => row("payments").focus())
    clickWithMouse(square("auth"))
    expect(expectCurrent().selected).toBe("auth")
    expect(focused()).toBe("payments")
    await next(mixed.toReversed())
    expect(expectCurrent().selected).toBe("auth")
    clickWithMouse(square("orders"))
    expect([focused(), expectCurrent().selected]).toEqual(["orders", "orders"])
  })

  test("works when the filter shows nothing", async () => {
    await openGate([route("a"), route("b")])
    filterBy("testing")
    act(() => showAll().focus())
    clickWithMouse(square("b"))
    expect(expectCurrent()).toMatchObject({ filter: "testing", selected: "b" })
    expect(focused()).toBe(showAll())
  })

  test.each(["unreachable", "hidden"])(
    "works while the data is old because the gate is %s",
    async (how) => {
      const { next } = await openGate()
      await (how === "hidden" ? hideTab() : next(failure))
      clickWithMouse(square("billing"))
      expect(expectOld().selected).toBe("billing")
      filterBy("testing")
      clickWithMouse(square("stock"))
      expect(expectOld()).toMatchObject({ filter: "testing", selected: "stock" })
    }
  )
})

test("odd names have a square that says and selects them", async () => {
  const odd = [
    " ",
    "a",
    "a ",
    "constructor",
    "__proto__",
    "0",
    "<b>orders</b>",
    "&amp;",
    "two\nlines",
    'a"]\\',
    "orders, testing",
    "x, was forwarded",
    "\ud83d\ude80",
    "payments-".repeat(60),
  ]
  await openGate(odd.map((name) => route(name, { prefix: "/x" })))
  expect(squareNames().toSorted()).toEqual(odd.toSorted())
  for (const name of odd) {
    clickWithMouse(square(name))
    expect([focused(), expectCurrent().selected]).toEqual([name, name])
  }
  filterBy("testing")
  for (const name of odd) {
    clickWithMouse(square(name))
    expect(expectCurrent().selected).toBe(name)
  }
})

describe("the look of the toolbar", () => {
  let css = ""

  beforeAll(async () => {
    const result = await build({
      root: `${import.meta.dirname}/..`,
      logLevel: "silent",
      build: { write: false, rollupOptions: { input: "src/index.css" } },
    })
    css = [result]
      .flat()
      .flatMap((bundle) => ("output" in bundle ? bundle.output : []))
      .map((file) =>
        file.type === "asset" && file.fileName.endsWith(".css")
          ? String(file.source)
          : ""
      )
      .join("")
  })

  function use(theme: string) {
    const dark = /@media \(prefers-color-scheme:\s*dark\)/g
    expect(css).toMatch(dark)
    const style = document.createElement("style")
    style.textContent =
      theme === "dark" ? css.replace(dark, "@media all") : css
    document.head.append(style)
    onTestFinished(() => style.remove())
  }

  const four = [
    kinds.unhealthy("a"),
    kinds.testing("b"),
    kinds["ready to test"]("c"),
    kinds.forwarded("d"),
  ]

  const looks = ["light", "dark"].flatMap((theme) =>
    ["current", "old"].map((how) => [how, theme])
  )

  function colorless(element: Element) {
    const style = getComputedStyle(element)
    return JSON.stringify({
      filled: style.backgroundColor !== "rgba(0, 0, 0, 0)",
      border: style.borderTopWidth === "0px" ? "none" : style.borderTopStyle,
      mark: element.querySelector("svg")?.innerHTML ?? "",
    })
  }

  function isGrey(color: string) {
    const [red, green, blue, alpha = 1] = (color.match(/[\d.]+/g) ?? [0, 0, 0])
      .map(Number)
    return (
      alpha === 0 ||
      Math.max(red, green, blue) - Math.min(red, green, blue) <= 14
    )
  }

  const colorsOf = (element: Element) => {
    const style = getComputedStyle(element)
    return [style.color, style.backgroundColor, style.borderTopColor]
  }

  test.each(looks)(
    "tells the four handlings apart without color when %s in %s",
    async (how, theme) => {
      use(theme)
      const { next } = await openGate(four)
      if (how === "old") {
        await next(failure)
      }
      expect(new Set(squareButtons().map(colorless)).size).toBe(4)
      const icons = filterButtons().map(
        (button) => button.querySelector("svg")?.innerHTML
      )
      expect(icons[0]).toBeUndefined()
      expect(new Set(icons).size).toBe(4)
    }
  )

  test.each(["light", "dark"])(
    "is grey with one outline for all squares when old in %s",
    async (theme) => {
      use(theme)
      const { next } = await openGate(four)
      expect(
        squareButtons().filter((button) => colorsOf(button).every(isGrey))
      ).toEqual([])
      await next(failure)
      expect(squareButtons().flatMap(colorsOf).filter((c) => !isGrey(c))).toEqual(
        []
      )
      const outlines = squareButtons().map((button) => {
        const { borderTopWidth, borderTopStyle, borderTopColor } =
          getComputedStyle(button)
        return [borderTopWidth, borderTopStyle, borderTopColor].join(" ")
      })
      expect(new Set(outlines).size).toBe(1)
      expect(outlines[0]).toMatch(/^1px solid /)
    }
  )

  test("fades the squares that the filter hides, also when old", async () => {
    use("light")
    const { next } = await openGate(four)
    const expected = {
      All: "",
      "turned away": "bcd",
      testing: "ad",
      forwarded: "abc",
    }
    const faded = () =>
      squareButtons()
        .filter((button) => Number(getComputedStyle(button).opacity || 1) < 0.5)
        .map(({ title }) => title[0])
        .join("")
    for (const answer of [four, failure]) {
      await next(answer)
      for (const filter of [...filters.slice(1), "All" as const]) {
        filterBy(filter)
        expect(faded()).toBe(expected[filter])
      }
    }
  })

  test("has a ring around the selected square only", async () => {
    use("light")
    await openGate(four)
    for (const name of ["b", "d", "a", "c"]) {
      clickWithMouse(square(name))
      for (const filter of filters) {
        filterBy(filter)
        const ringed = squareButtons().filter(
          (button) => getComputedStyle(button).outlineStyle === "solid"
        )
        expect(ringed).toEqual([square(name)])
      }
      filterBy("All")
    }
  })
})
