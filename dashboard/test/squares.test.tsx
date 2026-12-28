import { act, fireEvent, screen } from "@testing-library/react"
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
import {
  expectCurrent,
  expectOld,
  filterButtons,
  readPage,
  setTimeZone,
  squareButtons,
} from "./reading"
import {
  clickWithMouse,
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
  square,
  target,
  type Kind,
} from "./toolbar"

const oldStates = ["stale", "unreachable", "hidden"]

const byName = ["auth", "carts", "email", "fraud", "search", "stock"]

beforeEach(() => setTimeZone("UTC"))

function squareNames() {
  return readPage().squares!.map(({ name }) => name)
}

describe("the squares", () => {
  test("are sorted by name, whatever the health is", async () => {
    const { next } = await openTargets(mixed)
    expect(squareNames()).toEqual(byName)
    for (let turn = 0; turn < 10; turn++) {
      await next(
        mixed.map(({ name }, index) =>
          kinds[kindNames[(index * turn + turn) % 5]](name)
        )
      )
      expect(squareNames()).toEqual(byName)
    }
  })

  test("are sorted with English rules and by number", async () => {
    await openTargets(
      ["zeta", "api-10", "Beta", "\u00e4pfel", "api-2", "alpha"].map(
        (name, index) => kinds[kindNames[index % 5]](name)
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

  test.each(oldStates)("keep their place while results are %s", async (how) => {
    const page = await openTargets(mixed)
    await page.makeOld(how)
    expect(expectOld().squares!.map(({ name }) => name)).toEqual(byName)
  })

  test("say the health right after every answer, with any filter", async () => {
    const { next } = await openTargets([target("a"), target("b")])
    for (const filter of filters) {
      if (filter !== "All") {
        filterBy(filter)
      }
      for (const kind of kindNames) {
        await next([kinds[kind]("a"), target("b"), target("c")])
        const { health } = kinds[kind]("a")
        expect(squareButtons().map(({ title }) => title)).toEqual([
          `a, ${health}`,
          "b, healthy",
          "c, healthy",
        ])
        await next([target("b"), kinds[kind]("a")])
        expect(squareNames()).toEqual(["a", "b"])
      }
    }
  })

  const amounts = [
    [1, 1],
    [2, 2],
    [12, 2],
    [13, 3],
    [40, 3],
    [41, 4],
    [128, 4],
    [129, 5],
  ]

  test.each(amounts)("are one for each of %i targets", async (count, lines) => {
    const targets = Array.from({ length: count }, (_, index) =>
      kinds[kindNames[index % 5]](`svc-${index}`)
    )
    await openTargets(targets.toReversed())
    expect(squareNames()).toEqual(targets.map(({ name }) => name))
    const grid = document.querySelector<HTMLElement>(
      "main div[aria-hidden='true']"
    )!
    expect(grid.style.gridTemplateRows).toBe(`repeat(${lines}, 12px)`)
  })

  test("are one for each of 1000 targets", async () => {
    const targets = Array.from({ length: 1000 }, (_, index) =>
      target(`svc-${index}`)
    )
    await openTargets(targets)
    expect(squareButtons().map(({ title }) => title)).toEqual(
      targets.map(({ name }) => `${name}, healthy`)
    )
  })

  test("aren't there without results to show", async () => {
    const page = await openTargets(mixed)
    await page.next([])
    expect(readPage()).toMatchObject({ squares: [], filter: "All" })
    await page.makeOld("unreachable")
    expect(readPage()).not.toHaveProperty("squares")
  })

  test("are left out of the Tab order and for screen readers", async () => {
    const page = await openTargets(mixed)
    const check = () => {
      expect(squareButtons()).toHaveLength(6)
      expect(squareButtons().map(({ tabIndex }) => tabIndex)).toEqual(
        Array(6).fill(-1)
      )
      const heard: HTMLElement[] = screen.getAllByRole("button")
      expect(squareButtons().filter((one) => heard.includes(one))).toEqual([])
    }
    check()
    clickWithMouse(square("stock"))
    check()
    filterBy("unknown")
    check()
    await page.makeOld("stale")
    check()
  })
})

describe("a click on a square", () => {
  test.each(byName)("selects %s and moves to its row", async (name) => {
    await openTargets(mixed)
    clickWithMouse(square(name))
    expect(readPage().selected).toBe(name)
    expect(focused()).toBe(name)
    const order = names()
    press("ArrowDown")
    const following = order[Math.min(order.indexOf(name) + 1, 5)]
    expect([focused(), readPage().selected]).toEqual([following, following])
  })

  test("scrolls to the row", async () => {
    await openTargets(mixed)
    const scrolledTo: Element[] = []
    const spy = vi
      .spyOn(Element.prototype, "scrollIntoView")
      .mockImplementation(function (this: Element) {
        scrolledTo.push(this)
      })
    onTestFinished(() => spy.mockRestore())
    clickWithMouse(square("stock"))
    expect(scrolledTo).toContain(row("stock"))
    scrolledTo.length = 0
    clickWithMouse(square("stock"))
    expect(scrolledTo).toEqual([row("stock")])
  })

  test("on a faded one changes only the selection", async () => {
    await openTargets(mixed)
    filterBy("unhealthy")
    const before = document.activeElement
    clickWithMouse(square("stock"))
    expect(readPage()).toMatchObject({ filter: "unhealthy", selected: "stock" })
    expect(names()).toEqual(["auth", "carts"])
    expect(document.activeElement).toBe(before)

    act(() => row("carts").focus())
    clickWithMouse(square("email"))
    expect(readPage()).toMatchObject({ filter: "unhealthy", selected: "email" })
    expect(focused()).toBe("carts")

    clickWithMouse(square("auth"))
    expect([focused(), readPage().selected]).toEqual(["auth", "auth"])
  })

  test("works when the filter shows nothing", async () => {
    await openTargets([target("a"), target("b")])
    filterBy("unknown")
    act(() => showAll().focus())
    clickWithMouse(square("b"))
    expect(readPage()).toMatchObject({ filter: "unknown", selected: "b" })
    expect(focused()).toBe(showAll())
  })

  test.each(oldStates)("works while results are %s", async (how) => {
    const page = await openTargets(mixed)
    await page.makeOld(how)
    clickWithMouse(square("email"))
    expect(expectOld().selected).toBe("email")
    await page.makeCurrent()
    expect(expectCurrent().selected).toBe("email")
  })
})

describe("odd names", () => {
  const odd = [
    "",
    " ",
    "a",
    "a ",
    "constructor",
    "__proto__",
    "undefined",
    "0",
    "<b>orders</b>",
    "&amp;",
    "two\nlines",
    'a"]\\',
    "orders, unhealthy",
    "x, was healthy",
    "\ud83d\ude80",
    "payments-".repeat(60),
  ]

  test("have a square that says and selects them", async () => {
    const page = await openTargets(odd.map((name) => target(name)))
    expect(squareNames().toSorted()).toEqual(odd.toSorted())
    for (const name of odd) {
      clickWithMouse(square(name))
      expect(readPage().selected).toBe(name)
      expect(focused()).toBe(name)
    }
    filterBy("unhealthy")
    for (const name of odd) {
      clickWithMouse(square(name))
      expect(readPage().selected).toBe(name)
      await page.next(odd.toReversed().map((other) => target(other)))
      expect(readPage().selected).toBe(name)
    }
  })

  test.each(["", "constructor", "__proto__"])(
    "'%s' can enter, be left with the focus, and go",
    async (name) => {
      const others = [target("a"), kinds.unhealthy("b"), kinds.unhealthy("zz")]
      const { next } = await openTargets([...others, kinds.unhealthy(name)])
      filterBy("unhealthy")
      act(() => row(name).focus())
      fireEvent.click(row(name))
      await next([...others, target(name)])
      expect(names()).toEqual(["b", "zz"])
      expect(readPage().selected).toBe(name)
      expect(focused()).toBe(name === "constructor" ? "zz" : "b")
      await next(others)
      expect(readPage().selected).toBe("b")
    }
  )
})

describe("the look of the page", () => {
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
    expect(getComputedStyle(document.body).backgroundColor).toBe(
      theme === "dark" ? "rgb(11, 11, 13)" : "rgb(243, 243, 245)"
    )
  }

  const letters: Record<Kind, string> = {
    unhealthy: "a",
    unknown: "b",
    "not probed yet": "c",
    "healthy after a failure": "d",
    healthy: "e",
  }

  const everyKind = kindNames.map((kind) => kinds[kind](letters[kind]))

  function colorless(element: Element) {
    const style = getComputedStyle(element)
    return JSON.stringify({
      filled: style.backgroundColor !== "rgba(0, 0, 0, 0)",
      border: style.borderTopWidth === "0px" ? "none" : style.borderTopStyle,
      mark: element.querySelector("svg")?.innerHTML ?? "",
    })
  }

  function colorsOf(element: Element) {
    return [element, ...element.querySelectorAll("*")].flatMap((part) => {
      const style = getComputedStyle(part)
      return [
        style.color,
        style.backgroundColor,
        style.fill,
        style.stroke,
        ...(style.borderTopWidth === "0px" ? [] : [style.borderTopColor]),
      ]
    })
  }

  function isColored(color: string) {
    const parts = /^rgba?\((\d+), (\d+), (\d+)(?:, ([\d.]+))?\)$/.exec(color)
    if (!parts || parts[4] === "0") {
      expect(color).toMatch(/^(rgba\(0, 0, 0, 0\)|none|currentcolor|)$/i)
      return false
    }
    const [red, green, blue] = parts.slice(1, 4).map(Number)
    return Math.max(red, green, blue) - Math.min(red, green, blue) > 14
  }

  const themes = ["light", "dark"]

  const looks = themes.flatMap((theme) =>
    ["current", ...oldStates].map((how) => [how, theme])
  )

  test.each(looks)(
    "of the squares doesn't depend on color when %s in %s",
    async (how, theme) => {
      use(theme)
      const page = await openTargets(everyKind)
      if (how !== "current") {
        await page.makeOld(how)
      }
      const look = Object.fromEntries(
        kindNames.map((kind) => [kind, colorless(square(letters[kind]))])
      ) as Record<Kind, string>
      const { "healthy after a failure": failed, ...others } = look
      expect(new Set(Object.values(others)).size).toBe(4)
      expect([
        others.unhealthy,
        others.unknown,
        others["not probed yet"],
      ]).not.toContain(failed)
      if (how === "current") {
        expect(failed).not.toBe(others.healthy)
      }
    }
  )

  test("has the same mark in a square and in its row", async () => {
    const page = await openTargets(everyKind)
    const mark = (element: Element) =>
      element.querySelector("path")?.getAttribute("d")
    for (const how of ["current", "stale"]) {
      if (how === "stale") {
        await page.makeOld(how)
      }
      for (const name of ["a", "b", "d", "e"]) {
        expect(mark(square(name))).toBe(mark(row(name).closest("li")!))
      }
      expect(mark(square("a"))).not.toBe(mark(square("b")))
    }
  })

  test("fills the grid column by column", async () => {
    use("light")
    await openTargets(everyKind)
    const grid = square("a").parentElement!
    const { display, gridAutoFlow } = getComputedStyle(grid)
    expect([display, gridAutoFlow]).toEqual(["grid", "column"])
  })

  function expectDashed(...dashed: string[]) {
    for (const { name } of readPage().squares!) {
      const style = getComputedStyle(square(name))
      const isDashed = dashed.includes(name)
      expect([name, style.borderTopStyle === "dashed"]).toEqual([
        name,
        isDashed,
      ])
      if (isDashed) {
        expect(style.borderTopWidth).toBe("1px")
        expect(style.backgroundColor).toBe("rgba(0, 0, 0, 0)")
        expect(square(name).querySelector("path")).toBeNull()
      }
    }
  }

  test.each(themes)(
    "is dashed until a target is probed, in %s",
    async (theme) => {
      use(theme)
      const pending = ["a", "b"].map(kinds["not probed yet"])
      const page = await openTargets(pending)
      expectDashed("a", "b")
      await page.next(pending, { stale: true })
      expectDashed("a", "b")
      await page.next(pending)
      await page.makeOld("unreachable")
      expectDashed("a", "b")
      await page.makeCurrent()
      await page.next([target("a", "unknown", "ERROR"), pending[1]])
      expectDashed("b")
      for (const how of oldStates) {
        await page.makeOld(how)
        expectDashed("b")
        await page.makeCurrent()
      }
      filterBy("healthy")
      expectDashed("b")
    }
  )

  function colored(elements: Element[]) {
    return elements
      .filter((element) => colorsOf(element).some(isColored))
      .map((element) => element.getAttribute("title") ?? element.textContent)
  }

  test.each(themes)(
    "has color while results are current, in %s",
    async (theme) => {
      use(theme)
      await openTargets(everyKind)
      expect(colored(squareButtons())).toEqual([
        "a, unhealthy",
        "b, unknown",
        "d, healthy",
        "e, healthy",
      ])
      expect(colored(filterButtons())).toEqual([
        "1 unhealthy",
        "2 unknown",
        "2 healthy",
      ])
      const fills = squareButtons().map(
        (button) => getComputedStyle(button).backgroundColor
      )
      expect(fills.map(isColored)).toEqual([true, true, false, true, true])
      expect(new Set(fills).size).toBe(5)
    }
  )

  test.each(looks.filter(([how]) => how !== "current"))(
    "has no color left when %s in %s",
    async (how, theme) => {
      use(theme)
      const page = await openTargets(everyKind)
      await page.makeOld(how)
      for (const filter of [...healths, "All" as const]) {
        filterBy(filter)
        expect(colored(squareButtons())).toEqual([])
        expect(colored(filterButtons())).toEqual([])
      }
    }
  )

  function contrast(...colors: string[]) {
    const [dark, light] = colors
      .map((color) => {
        const [red, green, blue] = color
          .match(/[\d.]+/g)!
          .map((part) => Number(part) / 255)
          .map((part) =>
            part <= 0.03928 ? part / 12.92 : ((part + 0.055) / 1.055) ** 2.4
          )
        return 0.2126 * red + 0.7152 * green + 0.0722 * blue
      })
      .toSorted((a, b) => a - b)
    return (light + 0.05) / (dark + 0.05)
  }

  test.each(looks.filter(([how]) => how !== "current"))(
    "has the same clear outline on every square when %s in %s",
    async (how, theme) => {
      use(theme)
      const page = await openTargets(everyKind)
      await page.makeOld(how)
      const outlines = squareButtons().map((button) => {
        const { borderTopWidth, borderTopColor } = getComputedStyle(button)
        return `${borderTopWidth} ${borderTopColor}`
      })
      expect(new Set(outlines).size).toBe(1)
      const { borderTopWidth, borderTopColor } = getComputedStyle(square("e"))
      expect(borderTopWidth).toBe("1px")
      const { backgroundColor } = getComputedStyle(
        document.querySelector("main")!
      )
      expect(contrast(borderTopColor, backgroundColor)).toBeGreaterThan(3)
    }
  )

  test.each(themes)(
    "has no color in the text for no match, in %s",
    async (theme) => {
      use(theme)
      const page = await openTargets([target("a")])
      filterBy("unhealthy")
      expect(colored([screen.getByText("No unhealthy targets")])).toEqual([])
      await page.makeOld("stale")
      const text = screen.getByText("No targets were unhealthy")
      expect(colored([text])).toEqual([])
    }
  )

  test("fades exactly the squares that the filter hides", async () => {
    use("light")
    const page = await openTargets(everyKind)
    const faded = () =>
      squareButtons()
        .filter((button) => Number(getComputedStyle(button).opacity || 1) < 0.5)
        .map(({ title }) => title[0])
        .join("")
    const expected = {
      All: "",
      unhealthy: "bcde",
      unknown: "ade",
      healthy: "abc",
    }
    expect(faded()).toBe("")
    for (const how of ["current", ...oldStates]) {
      if (how !== "current") {
        await page.makeOld(how)
      }
      for (const filter of [...filters.slice(1), "All" as const]) {
        filterBy(filter)
        expect(faded()).toBe(expected[filter])
      }
      await page.makeCurrent()
    }
    filterBy("unhealthy")
    await page.next([kinds.unhealthy("e"), ...everyKind.slice(0, 4)])
    expect(faded()).toBe("bcd")
  })

  test("has a ring around the selected square only", async () => {
    use("light")
    const page = await openTargets(everyKind)
    const ringed = () =>
      squareButtons()
        .filter(
          (button) => getComputedStyle(button).outlineStyle === "solid"
        )
        .map(({ title }) => title[0])
    for (const name of ["a", "c", "e", "d", "b"]) {
      clickWithMouse(square(name))
      expect(ringed()).toEqual([name])
      filterBy("unhealthy")
      expect(ringed()).toEqual([name])
      await page.next(everyKind.toReversed())
      expect(ringed()).toEqual([name])
      filterBy("All")
    }
  })

  test.each(themes)("shows which filter is on, in %s", async (theme) => {
    use(theme)
    await openTargets(everyKind)
    const look = (element: Element) => {
      const style = getComputedStyle(element)
      return [style.backgroundColor, style.boxShadow, style.fontWeight].join()
    }
    const on = look(filterButton("All"))
    const off = look(filterButton("healthy"))
    expect(getComputedStyle(filterButton("All")).backgroundColor).not.toBe(
      getComputedStyle(filterButton("healthy")).backgroundColor
    )
    for (const filter of [...filters.slice(1), "All" as const]) {
      filterBy(filter)
      expect(filters.map((other) => look(filterButton(other)))).toEqual(
        filters.map((other) => (other === filter ? on : off))
      )
    }
  })

  test("hides the words for screen readers from the filters", async () => {
    use("light")
    const page = await openTargets(everyKind)
    await page.makeOld("stale")
    const past = filterButtons().flatMap((button) =>
      Array.from(button.querySelectorAll("*")).filter((part) =>
        /^(was|were) $/.test(part.textContent ?? "")
      )
    )
    expect(past).toHaveLength(3)
    for (const part of past) {
      const { position, width, height, overflow } = getComputedStyle(part)
      expect([position, width, height, overflow]).toEqual([
        "absolute",
        "1px",
        "1px",
        "hidden",
      ])
    }
  })
})
