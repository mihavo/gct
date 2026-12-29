import { cleanup, screen } from "@testing-library/react"
import { beforeEach, describe, expect, test, vi } from "vitest"
import {
  advance,
  followLink,
  goBack,
  goForward,
  hideTab,
  openPage,
  showTab,
} from "./dashboard"
import {
  classesIn,
  expectCurrent,
  expectOld,
  expectUnreachableWithRows,
  failure,
  focused,
  gateReply,
  kindNames,
  kinds,
  mixed,
  mixedInOrder,
  names,
  never,
  openGate,
  readGate,
  route,
  row,
} from "./gate"
import { setTimeZone } from "./reading"
import { clickWithMouse, press } from "./toolbar"

beforeEach(() => setTimeZone("UTC"))

const first = mixedInOrder[0]

function to(name: string) {
  return `/gate?route=${encodeURIComponent(name)}`
}

function click(name: string) {
  clickWithMouse(row(name))
  expect(readGate().selected).toBe(name)
}

function expectFocusAndSelection(name: string) {
  expect([focused(), readGate().selected]).toEqual([name, name])
}

const without = (name: string) => mixed.filter((other) => other.name !== name)

const odd = [
  " ",
  "A",
  "a ",
  "__proto__",
  "constructor",
  "0",
  "00",
  "<script>alert(1)</script>",
  "<b>orders</b>",
  "&amp;",
  "a&route=stock",
  "100%",
  "%73tock",
  "c++",
  "#1",
  'a"]\\',
  "../stock",
  "Stock",
  "παραγγελίες",
  "הזמנות",
  "注文",
  "\u202eorders",
  "two\nlines",
  "🐝",
  "payments-".repeat(60),
]

describe("a route named in the address", () => {
  test.each(mixedInOrder)("is selected when it is %s", async (name) => {
    await openGate(mixed, { address: to(name) })
    expect(expectCurrent().selected).toBe(name)
  })

  test.each(odd)("can be called %j", async (name) => {
    const named = route(name, { prefix: `/${name}` })
    const page = await openGate([...mixed, named], { address: to(name) })
    expect(expectCurrent()).toMatchObject({ selected: name })
    expect(
      expectCurrent().rows.find((shown) => shown.name === name)!.prefix
    ).toBe(`/${name}`)
    expect(screen.getByRole("main").querySelector("script, b")).toBeNull()

    click(first)
    await page.next([named, ...mixed.toReversed()])
    expect(expectCurrent().selected).toBe(first)
  })

  test("wins over the remembered route, at once and after the answer", async () => {
    const page = await openGate()
    click("search")
    await openPage("Checker")
    page.prepare(never)
    await followLink(to("stock"))
    expect(expectOld().selected).toBe("stock")
    await page.next(mixed.toReversed())
    expect(expectCurrent().selected).toBe("stock")
  })

  test("gives way to a click, which doesn't change the address", async () => {
    const { next } = await openGate(mixed, { address: to("stock") })
    const steps = window.history.length
    click("search")
    await next(mixed.toReversed())
    expect(expectCurrent().selected).toBe("search")
    expect(window.location.pathname + window.location.search).toBe(to("stock"))
    expect(window.history).toHaveLength(steps)
  })

  test("is selected again by the back and forward buttons and by a reload", async () => {
    await openGate(mixed, { address: to("stock") })
    click("search")
    await openPage("Checker")
    await goBack()
    expect(expectCurrent().selected).toBe("stock")

    await openPage("Checker")
    await followLink(to("billing"))
    click("search")
    await goBack()
    await goForward()
    expect(expectCurrent().selected).toBe("billing")

    click("search")
    const { pathname, search } = window.location
    cleanup()
    await openGate(mixed, { address: pathname + search })
    expect(expectCurrent().selected).toBe("billing")
  })

  test("is waited for while there is no answer that could have it", async () => {
    const page = await openGate()
    await openPage("Checker")
    page.prepare(failure)
    await followLink(to("new"))
    expect(expectOld().selected).toBe(first)
    await advance(4000)
    expect(expectUnreachableWithRows().selected).toBe(first)
    await page.next([...mixed, route("new")])
    expect(expectCurrent().selected).toBe("new")
  })

  test("isn't waited for after a click", async () => {
    const page = await openGate()
    await openPage("Checker")
    page.prepare(failure)
    await followLink(to("new"))
    click("orders")
    await page.next([...mixed, route("new")])
    expect(expectCurrent().selected).toBe("orders")
  })

  test.each(["new", "Stock", "stoc", "stock ", "toString"])(
    "that no route has selects the first one: %j",
    async (name) => {
      const page = await openGate()
      click("stock")
      await openPage("Checker")
      await followLink(to(name))
      expect(expectCurrent().selected).toBe(first)
      await page.next([...mixed, route(name)])
      expect(expectCurrent().selected).toBe(first)
    }
  )

  test.each(["/gate?target=stock", "/gate?text=stock", "/gate?Route=stock"])(
    "is only read from its own parameter: %s",
    async (address) => {
      await openGate(mixed, { address })
      expect(expectCurrent().selected).toBe(first)
    }
  )
})

describe("an empty route in the address", () => {
  const empty = ["/gate?route=", "/gate?route", "/gate?x=1&route=&y=2"]

  test.each(empty)("counts as no name when %s is loaded", async (address) => {
    await openGate([...mixed, route("")], { address })
    expect(expectCurrent().selected).toBe(first)
  })

  test.each(empty)("keeps the remembered route at %s", async (address) => {
    const page = await openGate()
    click("stock")
    await openPage("Checker")
    page.prepare(never)
    await followLink(address)
    expect(expectOld().selected).toBe("stock")
    await page.next(mixed.toReversed())
    expect(expectCurrent().selected).toBe("stock")

    click("search")
    await followLink(address)
    expect(expectCurrent().selected).toBe("search")
  })
})

describe("the selected route", () => {
  test("is the first one in the list, not in the answer", async () => {
    await openGate(mixed)
    expect(expectCurrent().selected).toBe(first)
    expect(mixed[0].name).not.toBe(first)
    expect(document.activeElement).toBe(document.body)
  })

  test("stays selected while it and the others change", async () => {
    const { next } = await openGate(mixed)
    click("orders")
    const orders = new Set<string>()
    for (let turn = 1; turn < 25; turn++) {
      await next(
        mixedInOrder.map((name, index) =>
          kinds[kindNames[(index * turn + turn) % kindNames.length]](name)
        )
      )
      expect(expectCurrent().selected).toBe("orders")
      expect(focused()).toBe("orders")
      orders.add(names().join())
    }
    expect(orders.size).toBeGreaterThan(4)
  })

  test("looks different from the others", async () => {
    await openGate([route("a"), route("b"), route("c")])
    const look = (name: string) => row(name).closest("li")!.className
    const [chosen, other] = [look("a"), look("b")]
    expect(chosen).not.toBe(other)
    click("b")
    expect(["a", "b", "c"].map(look)).toEqual([other, chosen, other])
  })

  test("is remembered while another page is open", async () => {
    const page = await openGate()
    click("stock")
    await openPage("Checker")
    page.prepare(mixed.toReversed())
    await openPage("Gate")
    expect(expectCurrent().selected).toBe("stock")
    await openPage("Checker")
    await goBack()
    expect(expectCurrent().selected).toBe("stock")
  })

  test("gives way to the first one when it is gone, also after it's back", async () => {
    const { next } = await openGate()
    click("stock")
    await next(without("stock"))
    expect(expectCurrent().selected).toBe(first)
    await next(mixed)
    expect(expectCurrent().selected).toBe(first)
  })

  test.each(["unreachable", "hidden"])(
    "can be changed while the data is old because the gate is %s",
    async (how) => {
      const page = await openGate()
      if (how === "hidden") {
        await hideTab()
      } else {
        await page.next(failure)
      }
      expectOld()
      click("billing")
      press("ArrowUp")
      expectOld()
      expectFocusAndSelection("search")
      page.prepare(mixed)
      await showTab()
      await advance(2000)
      expectCurrent()
      expectFocusAndSelection("search")
    }
  )
})

describe("the keyboard", () => {
  test("goes through both groups and stops at the ends", async () => {
    await openGate()
    row(first).focus()
    for (const name of mixedInOrder.slice(1)) {
      press("ArrowDown")
      expectFocusAndSelection(name)
    }
    press("ArrowDown")
    expectFocusAndSelection("stock")
    for (const name of mixedInOrder.toReversed().slice(1)) {
      press("ArrowUp")
      expectFocusAndSelection(name)
    }
    press("ArrowUp")
    expectFocusAndSelection(first)
    press("End")
    expectFocusAndSelection("stock")
    press("Home")
    expectFocusAndSelection(first)
  })

  test.each(["altKey", "ctrlKey", "metaKey", "shiftKey"])(
    "leaves keys with %s to the browser",
    async (modifier) => {
      await openGate()
      row(first).focus()
      for (const key of ["ArrowDown", "End"]) {
        press(key, { [modifier]: true })
        expectFocusAndSelection(first)
      }
    }
  )

  test("goes on from a route that moved to the other group", async () => {
    const { next } = await openGate()
    click("orders")
    await next([...without("orders"), kinds.forwarded("orders")])
    expectFocusAndSelection("orders")
    expect(names()).toEqual([
      "auth",
      "payments",
      "search",
      "billing",
      "orders",
      "stock",
    ])
    press("ArrowUp")
    expectFocusAndSelection("billing")

    await next([...without("billing"), kinds["breaker open"]("billing")])
    expectFocusAndSelection("billing")
    press("ArrowUp")
    expectFocusAndSelection("auth")
  })

  test("keeps the focus when a group appears and goes away", async () => {
    const { next } = await openGate([route("a"), route("b")])
    click("b")
    for (const kind of ["testing", "forwarded", "unhealthy"] as const) {
      await next([route("a"), kinds[kind]("b")])
      expectFocusAndSelection("b")
      await next([kinds[kind]("a"), kinds[kind]("b")])
      expectFocusAndSelection("b")
    }
  })

  test("goes to the selected route when the focused one is gone", async () => {
    const { next } = await openGate()
    click("search")
    await next(without("search"))
    expectCurrent()
    expectFocusAndSelection(first)
    press("ArrowDown")
    expectFocusAndSelection("orders")
  })

  test("doesn't take the focus from elsewhere when a row moves", async () => {
    const { next } = await openGate()
    click("orders")
    const link = screen.getByRole("link", { name: "Gate" })
    link.focus()
    await next([...without("orders"), kinds.forwarded("orders")])
    expect(document.activeElement).toBe(link)
    await next(without("orders"))
    expect(document.activeElement).toBe(link)
  })

  test("survives a list without routes", async () => {
    const { next } = await openGate()
    click("orders")
    await next([])
    expect(readGate().selected).toBeUndefined()
    await next(failure)
    await next(mixed)
    expect(expectCurrent().selected).toBe(first)
    row(first).focus()
    press("End")
    expectFocusAndSelection("stock")
  })

  test("scrolls to the focused row when another one moves", async () => {
    const { next } = await openGate()
    row(first).focus()
    press("End")
    const scroll = vi.spyOn(Element.prototype, "scrollIntoView")
    const moved = [...without("billing"), kinds.testing("billing")]
    await next(moved)
    expect(scroll.mock.contexts).toEqual([row("stock")])
    scroll.mockClear()
    await next(moved.toReversed())
    expect(scroll).not.toHaveBeenCalled()
    scroll.mockRestore()
  })
})

test("a changed checker keeps the rows and their selection", async () => {
  const unknown = mixedInOrder.map(kinds["forwarded with unknown health"])
  const page = await openGate(() => gateReply(unknown))
  click("search")
  const before = classesIn(row("search"))
  await page.next(() => gateReply(unknown, { checker: "not_used" }))
  expectFocusAndSelection("search")
  expect(classesIn(row("search"))).toBe(before)
})
