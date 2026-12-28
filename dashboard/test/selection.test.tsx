import { act, fireEvent, screen } from "@testing-library/react"
import {
  beforeEach,
  describe,
  expect,
  onTestFinished,
  test,
  vi,
} from "vitest"
import { advance, hideTab, openDashboard, showTab } from "./dashboard"
import {
  expectCurrent,
  expectOld,
  readPage,
  reply,
  rowButtons,
  setTimeZone,
  type Row,
} from "./reading"

const keys = ["ArrowDown", "ArrowUp", "Home", "End"]

const failure = () => new Response("broke", { status: 500 })

beforeEach(() => setTimeZone("UTC"))

function target(name: string, health = "healthy", result = "OK"): Row {
  if (result === "PENDING") {
    return { name, health, result, failed_in_a_row: 0 }
  }
  return {
    name,
    health,
    result,
    status: { OK: 200, FAIL: 500 }[result],
    duration_ms: 7,
    failed_in_a_row: result === "OK" ? 0 : health === "unhealthy" ? 2 : 1,
    probed_at: "2026-12-28T14:02:07Z",
  }
}

const kinds = {
  unhealthy: (name: string) => target(name, "unhealthy", "FAIL"),
  unknown: (name: string) => target(name, "unknown", "TIMEOUT"),
  "not probed yet": (name: string) => target(name, "unknown", "PENDING"),
  "healthy after a failure": (name: string) => target(name, "healthy", "FAIL"),
  healthy: (name: string) => target(name),
}

type Kind = keyof typeof kinds

const kindNames = Object.keys(kinds) as Kind[]

const mixed = [
  target("stock"),
  target("carts", "unhealthy", "FAIL"),
  target("search", "unknown", "PENDING"),
  target("auth", "unhealthy", "TIMEOUT"),
  target("email", "healthy", "FAIL"),
  target("fraud", "unknown", "ERROR"),
]

const mixedInOrder = ["auth", "carts", "fraud", "search", "email", "stock"]

async function openTargets(targets: Row[]) {
  let answer = () => reply({ targets })
  const page = await openDashboard(() => answer())
  return {
    ...page,
    next: async (following: Row[] | (() => Response), changes = {}) => {
      answer =
        typeof following === "function"
          ? following
          : () => reply({ targets: following, ...changes })
      await advance(2000)
    },
  }
}

function selected() {
  return readPage().selected
}

function names() {
  return readPage().rows.map(({ name }) => name)
}

function row(name: string) {
  return rowButtons().find((button) => button.textContent === name)!
}

function focused() {
  const element = document.activeElement
  return rowButtons().some((button) => button === element)
    ? element!.textContent
    : element
}

function click(name: string) {
  fireEvent.click(row(name))
  expect(selected()).toBe(name)
}

function press(key: string, changes: object = {}) {
  const goesOn = fireEvent.keyDown(document.activeElement!, { key, ...changes })
  return goesOn ? "left to the browser" : "handled"
}

function expectFocusAndSelection(name: string) {
  expect([focused(), selected()]).toEqual([name, name])
}

function focusSelected() {
  row(selected()!).focus()
}

describe("the first target in the list", () => {
  test.each(kindNames)(
    "is selected when the most urgent one is %s",
    async (kind) => {
      const others = kindNames.slice(kindNames.indexOf(kind))
      const targets = others.map((other, index) =>
        kinds[other](`${"zyxwv"[index]}-target`)
      )
      await openTargets([...targets.toReversed(), kinds[kind]("z-again")])
      expect(names()[0]).toBe("z-again")
      expect(selected()).toBe("z-again")
    }
  )

  const beforeRows: Record<string, () => Response | Promise<Response>> = {
    "the checker couldn't be reached": failure,
    "the checker had no targets": () => reply({ targets: [] }),
    "the answer wasn't valid": () => Response.json({ targets: mixed }),
    "the checker hung": () => new Promise<Response>(() => {}),
  }

  test.each(Object.entries(beforeRows))(
    "is selected when %s at first",
    async (_, checker) => {
      let answer = checker
      await openDashboard(() => answer())
      await advance(6000)
      expect(selected()).toBeUndefined()

      answer = () => reply({ targets: mixed })
      await advance(2000)
      expect(selected()).toBe("auth")
      expect(document.activeElement).toBe(document.body)
    }
  )

  test("is selected when the page is opened in a hidden tab", async () => {
    await hideTab()
    await openTargets(mixed)
    expect(selected()).toBeUndefined()
    await showTab()
    await advance(0)
    expect(selected()).toBe("auth")
  })
})

describe("the selected target", () => {
  test.each(mixedInOrder)("is %s after a click on it", async (name) => {
    const { next } = await openTargets(mixed)
    click(name)
    expect(focused()).toBe(name)
    await next(mixed.toReversed())
    expect(selected()).toBe(name)
  })

  test.each(["never touched", "clicked", "reached with the keyboard"])(
    "stays when the order changes with every answer and it was %s",
    async (how) => {
      const { next } = await openTargets(mixed)
      if (how === "clicked") {
        click("search")
      } else if (how !== "never touched") {
        focusSelected()
        press("End")
      }
      const name = selected()!
      const orders = new Set<string>()
      for (let turn = 1; turn <= 15; turn++) {
        await next(
          mixedInOrder.map((other, index) => {
            const changed = kinds[kindNames[(index * turn + turn) % 5]](other)
            return changed.duration_ms === undefined
              ? changed
              : { ...changed, duration_ms: turn }
          })
        )
        expect(selected()).toBe(name)
        orders.add(names().join())
      }
      expect(orders.size).toBeGreaterThan(4)
    }
  )

  test("is the only row that looks selected", async () => {
    const { next } = await openTargets(mixed)
    const look = (name: string) => row(name).closest("li")!.className
    const selectedLook = look("auth")
    const otherLook = look("carts")
    expect(selectedLook).not.toBe(otherLook)
    for (const name of mixedInOrder) {
      click(name)
      await next(mixed.toReversed())
      expect(mixedInOrder.map(look)).toEqual(
        mixedInOrder.map((other) => (other === name ? selectedLook : otherLook))
      )
    }
  })

  test("stays when others become unhealthy above it", async () => {
    const { next } = await openTargets([target("b"), target("c"), target("d")])
    expect(selected()).toBe("b")
    await next([target("b"), target("c", "unhealthy", "FAIL"), target("d")])
    expect(names()).toEqual(["c", "b", "d"])
    expect(selected()).toBe("b")
    await next([
      target("a", "unhealthy", "FAIL"),
      target("b"),
      target("c", "unhealthy", "FAIL"),
      target("d", "unhealthy", "FAIL"),
    ])
    expect(names()).toEqual(["a", "c", "d", "b"])
    expect(selected()).toBe("b")
  })

  test("stays when it was selected before the first results", async () => {
    const { next } = await openTargets([
      target("a", "unknown", "PENDING"),
      target("b", "unknown", "PENDING"),
    ])
    expect(selected()).toBe("a")
    await next([target("a"), target("b", "unhealthy", "FAIL")])
    expect(names()).toEqual(["b", "a"])
    expect(selected()).toBe("a")
  })

  const absences: Record<string, { others: Row[]; then: string }> = {
    "is removed": {
      others: mixed.filter(({ name }) => name !== "email"),
      then: "auth",
    },
    "is renamed": {
      others: mixed.map((other) =>
        other.name === "email" ? { ...other, name: "Email" } : other
      ),
      then: "auth",
    },
    "is removed and another one is first": {
      others: [target("stock"), target("zebra", "unhealthy", "FAIL")],
      then: "zebra",
    },
  }

  test.each(Object.entries(absences))(
    "gives way to the first one when it %s, also after it's back",
    async (_, { others, then }) => {
      const { next } = await openTargets(mixed)
      click("email")
      await next(others)
      expect(names()[0]).toBe(then)
      expect(selected()).toBe(then)

      const added = others.filter(
        ({ name }) => !mixed.some((other) => other.name === name)
      )
      await next([...mixed, ...added])
      expect(names()).toContain("email")
      expect(selected()).toBe(then)
    }
  )

  test("is the first one again after an answer without targets", async () => {
    const { next } = await openTargets(mixed)
    click("stock")
    await next([])
    expect(readPage()).toMatchObject({ rows: [], selected: undefined })
    await next(failure)
    expect(selected()).toBeUndefined()
    await next(mixed)
    expect(selected()).toBe("auth")
  })

  test("can be the only one and change its health", async () => {
    const { next } = await openTargets([target("orders")])
    for (const kind of [...kindNames, ...kindNames.toReversed()]) {
      await next([kinds[kind]("orders")])
      expect(selected()).toBe("orders")
      expect(names()).toEqual(["orders"])
    }
  })

  test.each(["stale", "unreachable", "hidden"])(
    "stays, and can be changed, while the results are %s",
    async (how) => {
      const page = await openTargets(mixed)
      const makeOld = async () => {
        if (how === "hidden") {
          await hideTab()
        } else if (how === "stale") {
          await page.next(mixed, { stale: true })
        } else {
          await page.next(failure)
        }
      }
      const makeCurrent = async () => {
        await showTab()
        await page.next(mixed)
      }

      click("fraud")
      await makeOld()
      expect(expectOld().selected).toBe("fraud")
      click("stock")
      press("ArrowUp")
      expect(expectOld().selected).toBe("email")
      await makeCurrent()
      expect(expectCurrent().selected).toBe("email")

      await makeOld()
      await page.next(() => reply({ targets: [target("stock")] }))
      await showTab()
      await advance(0)
      expect(expectCurrent().selected).toBe("stock")
    }
  )

  test("isn't changed by a failed or invalid answer in between", async () => {
    const { next } = await openTargets(mixed)
    click("search")
    for (const answer of [failure, () => Response.json({}), failure]) {
      await next(answer)
      expect(expectOld().selected).toBe("search")
    }
    await next(mixed.toReversed())
    expect(expectCurrent().selected).toBe("search")
  })
})

describe("odd names", () => {
  const odd = [
    "",
    " ",
    "  ",
    "a",
    "A",
    "a ",
    " a",
    "\u00e9",
    "e\u0301",
    "constructor",
    "__proto__",
    "hasOwnProperty",
    "undefined",
    "null",
    "0",
    "00",
    "<b>orders</b>",
    "&amp;",
    "\u05d4\u05d6\u05de\u05e0\u05d5\u05ea",
    "\u202eorders",
    "two\nlines",
    'a"]\\',
    "\ud83d\ude80",
    "payments-".repeat(60),
  ]

  test("can each be selected and stay selected", async () => {
    const targets = odd.map((name) => target(name))
    const { next } = await openTargets(targets)
    let turned = false
    for (const name of odd) {
      click(name)
      turned = !turned
      await next(turned ? targets.toReversed() : targets)
      expectFocusAndSelection(name)
    }
  })

  test("can each be reached with the keyboard", async () => {
    await openTargets(odd.map((name) => target(name)))
    focusSelected()
    press("Home")
    const reached = [selected()]
    for (let count = 1; count < odd.length; count++) {
      press("ArrowDown")
      expectFocusAndSelection(selected()!)
      reached.push(selected())
    }
    expect(reached).toEqual(names())
    expect(reached.toSorted()).toEqual(odd.toSorted())
  })

  test.each(["", "__proto__", "constructor"])(
    "'%s' keeps the focus in another group, and loses it when gone",
    async (name) => {
      const others = [target("a"), target("b", "unhealthy", "FAIL")]
      const { next } = await openTargets([...others, target(name)])
      click(name)
      await next([...others, target(name, "unhealthy", "FAIL")])
      expectFocusAndSelection(name)
      await next(others)
      expectFocusAndSelection("b")
    }
  )
})

describe("the keyboard", () => {
  test("goes through the list as it is shown, across the groups", async () => {
    await openTargets(mixed)
    expect(readPage().groups).toHaveLength(3)
    focusSelected()
    for (const name of mixedInOrder.slice(1)) {
      expect(press("ArrowDown")).toBe("handled")
      expectFocusAndSelection(name)
    }
    for (const name of mixedInOrder.toReversed().slice(1)) {
      expect(press("ArrowUp")).toBe("handled")
      expectFocusAndSelection(name)
    }
  })

  test("stops at both ends and never scrolls the page instead", async () => {
    await openTargets(mixed)
    focusSelected()
    for (const [key, name] of [
      ["ArrowUp", "auth"],
      ["Home", "auth"],
      ["End", "stock"],
      ["End", "stock"],
      ["ArrowDown", "stock"],
      ["ArrowDown", "stock"],
      ["ArrowUp", "email"],
      ["Home", "auth"],
    ]) {
      expect(press(key)).toBe("handled")
      expectFocusAndSelection(name)
    }
  })

  test.each(keys)("stays on the only target with %s", async (key) => {
    await openTargets([target("orders")])
    focusSelected()
    expect(press(key)).toBe("handled")
    expectFocusAndSelection("orders")
  })

  test.each(["altKey", "ctrlKey", "metaKey", "shiftKey"])(
    "leaves keys with %s to the browser",
    async (modifier) => {
      await openTargets(mixed)
      click("fraud")
      for (const key of keys) {
        expect(press(key, { [modifier]: true })).toBe("left to the browser")
        expectFocusAndSelection("fraud")
      }
    }
  )

  test.each([
    "Tab",
    "Enter",
    " ",
    "Escape",
    "PageDown",
    "PageUp",
    "ArrowLeft",
    "ArrowRight",
    "a",
    "Delete",
    "toString",
  ])("leaves '%s' to the browser", async (key) => {
    await openTargets(mixed)
    click("fraud")
    expect(press(key)).toBe("left to the browser")
    expectFocusAndSelection("fraud")
  })

  test("does nothing in the list while the focus is elsewhere", async () => {
    await openTargets(mixed)
    for (const key of keys) {
      expect(press(key)).toBe("left to the browser")
    }
    const link = screen.getByRole("link", { name: "Checker" })
    link.focus()
    expect(press("End")).toBe("left to the browser")
    expect(focused()).toBe(link)
    expect(selected()).toBe("auth")
  })

  test("can hold a key down", async () => {
    const targets = Array.from({ length: 40 }, (_, index) =>
      target(`api-${index}`)
    )
    await openTargets(targets)
    focusSelected()
    act(() => {
      for (let count = 0; count < 25; count++) {
        press("ArrowDown", { repeat: true })
      }
    })
    expectFocusAndSelection("api-25")
    for (let count = 0; count < 60; count++) {
      expect(press("ArrowDown", { repeat: true })).toBe("handled")
    }
    expectFocusAndSelection("api-39")
  })

  test("follows the order shown now when it changes between two keys", async () => {
    const { next } = await openTargets(mixed)
    focusSelected()
    for (let turn = 0; turn < 12; turn++) {
      await next(
        mixedInOrder.map((name, index) =>
          kinds[kindNames[(index * 3 + turn * 2) % 5]](name)
        )
      )
      const list = names()
      const from = list.indexOf(selected()!)
      const down = turn % 3 !== 2
      press(down ? "ArrowDown" : "ArrowUp")
      expectFocusAndSelection(
        list[Math.min(list.length - 1, Math.max(0, from + (down ? 1 : -1)))]
      )
    }
  })

  test("works in rows that are old", async () => {
    const { next } = await openTargets(mixed)
    focusSelected()
    await next(failure)
    for (const name of mixedInOrder.slice(1)) {
      press("ArrowDown")
      expectFocusAndSelection(name)
      expectOld()
    }
  })
})

describe("the focus", () => {
  const moves = kindNames.flatMap((from) =>
    kindNames.filter((to) => to !== from).map((to) => [from, to] as const)
  )

  test.each(moves)(
    "stays on a target that was %s and is now %s",
    async (from, to) => {
      const others = kindNames.flatMap((kind) => [
        kinds[kind](`a ${kind}`),
        kinds[kind](`z ${kind}`),
      ])
      const { next } = await openTargets([...others, kinds[from]("moving")])
      click("moving")
      const before = names()
      await next([...others, kinds[to]("moving")])
      expect(names()).not.toEqual(before)
      expectFocusAndSelection("moving")

      const list = names()
      press("ArrowDown")
      expectFocusAndSelection(list[list.indexOf("moving") + 1])
    }
  )

  test.each(moves)(
    "stays on the only target when it was %s and is now %s",
    async (from, to) => {
      const { next } = await openTargets([kinds[from]("orders")])
      focusSelected()
      await next([kinds[to]("orders")])
      expectFocusAndSelection("orders")
    }
  )

  test("is scrolled to when only other rows move", async () => {
    const auth = target("auth", "unhealthy", "FAIL")
    const orders = target("orders", "unhealthy", "FAIL")
    const { next } = await openTargets([auth, orders, target("users")])
    focusSelected()
    press("End")
    expectFocusAndSelection("users")

    const scrolledTo: Element[] = []
    const spy = vi
      .spyOn(Element.prototype, "scrollIntoView")
      .mockImplementation(function (this: Element) {
        scrolledTo.push(this)
      })
    onTestFinished(() => spy.mockRestore())
    await next([auth, orders, target("users")])
    expect(scrolledTo).toEqual([])
    await next([target("auth"), orders, target("users")])
    expect(names()).toEqual(["orders", "auth", "users"])
    expect(scrolledTo).toEqual([document.activeElement])
  })

  test("goes to the newly selected target when its own is gone", async () => {
    const { next } = await openTargets(mixed)
    click("email")
    await next(mixed.filter(({ name }) => name !== "email"))
    expectFocusAndSelection("auth")
    press("ArrowDown")
    expectFocusAndSelection("carts")
    await next([target("new")])
    expectFocusAndSelection("new")
  })

  test("stays on a row that isn't the selected one", async () => {
    const { next } = await openTargets(mixed)
    row("stock").focus()
    expect(selected()).toBe("auth")
    await next(
      mixed.map((other) =>
        other.name === "stock" ? kinds.unhealthy("stock") : other
      )
    )
    expect([focused(), selected()]).toEqual(["stock", "auth"])
    press("ArrowUp")
    expectFocusAndSelection("carts")
  })

  test.each(["the page", "a link"])(
    "is left alone when it's on %s",
    async (where) => {
      const { next } = await openTargets(mixed)
      click("email")
      const elsewhere =
        where === "a link"
          ? screen.getByRole("link", { name: "Checker" })
          : document.body
      row("email").blur()
      elsewhere.focus()

      const without = mixed.filter(({ name }) => name !== "email")
      for (const targets of [
        mixed.toReversed(),
        [...without, kinds.unhealthy("email")],
        [...without, kinds.healthy("email")],
        without,
        mixed,
        [],
        mixed,
      ]) {
        await next(targets)
        expect(document.activeElement).toBe(elsewhere)
      }
    }
  )

  test("isn't taken back after a target moved with it once", async () => {
    const { next } = await openTargets([target("a"), target("b")])
    click("b")
    await next([target("a"), kinds.unhealthy("b")])
    expectFocusAndSelection("b")
    const link = screen.getByRole("link", { name: "Checker" })
    link.focus()
    await next([target("a"), target("b")])
    await next([target("a")])
    await next([kinds.unhealthy("a")])
    expect(document.activeElement).toBe(link)
  })

  test("isn't moved to a new element when only values change", async () => {
    const { next } = await openTargets(mixed)
    click("carts")
    const element = document.activeElement
    for (const duration_ms of [8, 9000]) {
      await next(
        mixed.map((other) =>
          other.name === "carts"
            ? { ...other, result: "TIMEOUT", status: undefined, duration_ms }
            : other
        )
      )
      expect(document.activeElement).toBe(element)
      expectFocusAndSelection("carts")
    }
  })

  test("stays when the page changes its state", async () => {
    const { next } = await openTargets(mixed)
    click("carts")
    await next(mixed, { stale: true })
    expectFocusAndSelection("carts")
    await next(failure)
    expectFocusAndSelection("carts")
    await next(mixed)
    expectFocusAndSelection("carts")
    await hideTab()
    expectFocusAndSelection("carts")
    await showTab()
    await advance(0)
    expectFocusAndSelection("carts")
    expectCurrent()
  })

  test("stays when the first results arrive", async () => {
    const pending = mixed.map(({ name }) => kinds["not probed yet"](name))
    const { next } = await openTargets(pending)
    click("stock")
    await next(pending, { stale: true })
    expectFocusAndSelection("stock")
    await next(mixed)
    expectFocusAndSelection("stock")
  })
})
