import { cleanup, screen } from "@testing-library/react"
import { beforeEach, describe, expect, test, vi } from "vitest"
import {
  advance,
  followLink,
  goBack,
  holdAnswers,
  openDashboardAt,
  openPage,
} from "./dashboard"
import {
  expectCurrent,
  expectOld,
  readPage,
  readPanel,
  reply,
  setTimeZone,
  type Row,
} from "./reading"
import {
  clickWithMouse,
  failure,
  filterBy,
  mixed,
  names,
  row,
  showAll,
  square,
  target,
} from "./toolbar"

vi.mock("@/gate/page", () => import("./stand-ins"))

beforeEach(() => setTimeZone("UTC"))

const first = "auth"

async function open(address: string, targets: Row[] = mixed) {
  const answers: { checker: () => Response | Promise<Response> } = {
    checker: () => reply({ targets }),
  }
  const page = await openDashboardAt(address, {
    checker: () => answers.checker(),
    gate: () => new Response("3 routes"),
  })
  return {
    ...page,
    next: async (following: Row[]) => {
      answers.checker = () => reply({ targets: following })
      await advance(2000)
    },
    prepare: (checker: () => Response | Promise<Response>) => {
      answers.checker = checker
    },
  }
}

function to(name: string) {
  return `/checker?target=${encodeURIComponent(name)}`
}

describe("a target named in the address", () => {
  test.each(["auth", "carts", "fraud", "search", "email", "stock"])(
    "is selected when the page opens with %s",
    async (name) => {
      await open(to(name))

      expect(expectCurrent()).toMatchObject({ selected: name, filter: "All" })
    }
  )

  test("is also read at /", async () => {
    await open("/?target=stock")

    expect(expectCurrent().selected).toBe("stock")
  })

  test.each([
    "orders 2",
    "a&target=stock",
    "100%",
    "%73tock",
    "c++",
    "#1",
    "a=b",
    "<b>orders</b>",
    '"quoted"',
    "../stock",
    "\u03b3\u03c1\u03b1\u03bc\u03bc\u03ae",
    "\ud83d\udc1d",
    "__proto__",
    "constructor",
    "Stock",
    " stock",
  ])("can be called %j", async (name) => {
    await open(to(name), [...mixed, target(name)])

    expect(expectCurrent().selected).toBe(name)
  })

  test("wins over the remembered selection", async () => {
    await open("/checker")
    clickWithMouse(row("carts"))
    await openPage("Gate")
    await followLink(to("stock"))

    expect(expectCurrent().selected).toBe("stock")
  })

  test("wins over it while the old rows are shown", async () => {
    const { prepare } = await open("/checker")
    clickWithMouse(row("carts"))
    await openPage("Gate")
    const held = holdAnswers()
    prepare(() => held.program(new Request("http://checker.test")))
    await followLink(to("stock"))

    expect(expectOld().selected).toBe("stock")
    held.requests[0].resolve(reply({ targets: mixed.toReversed() }))
    await advance(0)
    expect(expectCurrent().selected).toBe("stock")
  })

  test("is selected again by the back button and by a reload", async () => {
    await open(to("stock"))
    clickWithMouse(row("carts"))
    expect(window.location.search).toBe("?target=stock")
    expect(expectCurrent().selected).toBe("carts")

    await openPage("Gate")
    await goBack()
    expect(window.location.search).toBe("?target=stock")
    expect(expectCurrent().selected).toBe("stock")

    clickWithMouse(row("carts"))
    const { pathname, search } = window.location
    cleanup()
    await open(pathname + search)
    expect(expectCurrent().selected).toBe("stock")
  })

  test("stays selected when the page is opened again without a name", async () => {
    await open(to("stock"))
    await openPage("Gate")
    await openPage("Checker")

    expect(window.location.search).toBe("")
    expect(expectCurrent().selected).toBe("stock")
  })

  test("gives way to a click and doesn't come back", async () => {
    const { next } = await open(to("stock"))
    const steps = window.history.length
    clickWithMouse(square("fraud"))
    await next(mixed.toReversed())

    expect(expectCurrent().selected).toBe("fraud")
    expect(window.location.pathname + window.location.search).toBe(to("stock"))
    expect(window.history).toHaveLength(steps)
  })

  test("stays selected when others become more urgent", async () => {
    const { next } = await open(to("stock"))
    await next([...mixed, target("aaa", "unhealthy", "FAIL")])

    expect(expectCurrent().selected).toBe("stock")
  })

  test("can be followed from the Checker page itself", async () => {
    await open(to("stock"))
    await followLink(to("fraud"))

    expect(expectCurrent().selected).toBe("fraud")
  })

  test("can change before the first answer", async () => {
    const held = holdAnswers()
    const { prepare } = await open("/gate")
    prepare(() => held.program(new Request("http://checker.test")))
    await followLink(to("stock"))
    await openPage("Gate")
    await followLink(to("fraud"))
    held.requests.at(-1)!.resolve(reply({ targets: mixed }))
    await advance(0)

    expect(expectCurrent().selected).toBe("fraud")
  })
})

describe("the wait for a target named in the address", () => {
  test("outlasts answers that never came", async () => {
    const { prepare, next } = await open("/gate")
    prepare(failure)
    await followLink(to("stock"))
    await advance(6000)
    expect(readPanel()).toBeUndefined()

    await next(mixed)
    expect(expectCurrent().selected).toBe("stock")
  })

  test("outlasts old rows that don't have it", async () => {
    const { prepare, next } = await open("/checker")
    await openPage("Gate")
    prepare(failure)
    await followLink(to("new"))
    expect(expectOld().selected).toBe(first)
    await advance(4000)
    expect(expectOld().selected).toBe(first)

    await next([...mixed, target("new")])
    expect(expectCurrent().selected).toBe("new")
  })

  test("outlasts an earlier answer without targets", async () => {
    const { prepare, next } = await open("/checker", [])
    await openPage("Gate")
    const held = holdAnswers()
    prepare(() => held.program(new Request("http://checker.test")))
    await followLink(to("stock"))

    await next(mixed)
    expect(expectCurrent().selected).toBe("stock")
  })

  test("ends with a click", async () => {
    const { prepare, next } = await open("/checker")
    await openPage("Gate")
    prepare(failure)
    await followLink(to("new"))
    clickWithMouse(row("carts"))

    await next([...mixed, target("new")])
    expect(expectCurrent().selected).toBe("carts")
  })

  test("ends with the first new answer", async () => {
    const { next } = await open(to("new"))
    expect(expectCurrent().selected).toBe(first)

    await next([...mixed, target("new")])
    expect(expectCurrent().selected).toBe(first)
  })
})

describe("a name in the address that no target has", () => {
  test.each(["new", "Auth", "aut", "auth ", "__proto__", "toString"])(
    "selects the first target for %j",
    async (name) => {
      await open(to(name))

      expect(expectCurrent().selected).toBe(first)
    }
  )

  test("selects the first target also over a remembered selection", async () => {
    await open("/checker")
    clickWithMouse(row("stock"))
    await openPage("Gate")
    await followLink(to("new"))

    expect(expectCurrent().selected).toBe(first)
  })

  test("is no error without any targets", async () => {
    const { next } = await open(to("stock"), [])
    expect(readPage()).toMatchObject({ summary: "No targets", alert: "" })

    await next([target("only")])
    expect(expectCurrent().selected).toBe("only")
  })
})

describe("a remembered filter", () => {
  test("stays on when it hides the target named in the address", async () => {
    await open("/checker")
    filterBy("unhealthy")
    await openPage("Gate")
    await followLink(to("stock"))

    expect(expectCurrent()).toMatchObject({
      filter: "unhealthy",
      selected: "stock",
    })
    expect(names()).toEqual(["auth", "carts"])
    expect(readPanel()!.name).toBe("stock")

    filterBy("All")
    expect(expectCurrent().selected).toBe("stock")
    expect(names()).toContain("stock")
  })

  test("stays on when it also shows that target", async () => {
    await open("/checker")
    filterBy("unhealthy")
    await openPage("Gate")
    await followLink(to("carts"))

    expect(expectCurrent()).toMatchObject({
      filter: "unhealthy",
      selected: "carts",
    })
  })

  test("stays on when it shows no target at all", async () => {
    await open("/checker", [target("stock"), target("email")])
    filterBy("unknown")
    await openPage("Gate")
    await followLink(to("stock"))

    expect(expectCurrent()).toMatchObject({
      filter: "unknown",
      selected: "stock",
    })
    showAll()
  })
})

describe("an empty target in the address", () => {
  const empty = [
    "/checker?target=",
    "/checker?target",
    "/?target=",
    "/checker?x=1&target=&y=2",
  ]

  test.each(empty)("counts as no name when %s is loaded", async (address) => {
    const { next } = await open(address, [...mixed, target("")])
    expect(expectCurrent()).toMatchObject({ selected: first, filter: "All" })

    await next([target(""), target("aaa", "unhealthy", "FAIL"), ...mixed])
    expect(expectCurrent().selected).toBe(first)
  })

  test("counts as no name when the first answer is late", async () => {
    const held = holdAnswers()
    const { prepare } = await open("/gate")
    prepare(() => held.program(new Request("http://checker.test")))
    await followLink("/checker?target=")
    screen.getByText("Loading targets")
    expect(readPanel()).toBeUndefined()

    held.requests[0].resolve(reply({ targets: [...mixed, target("")] }))
    await advance(0)
    expect(expectCurrent().selected).toBe(first)
  })

  test.each(empty)(
    "keeps the remembered selection and filter when %s is followed",
    async (address) => {
      const { prepare } = await open("/checker", [...mixed, target("")])
      clickWithMouse(row("carts"))
      filterBy("unhealthy")
      await openPage("Gate")
      const held = holdAnswers()
      prepare(() => held.program(new Request("http://checker.test")))
      await followLink(address)

      expect(expectOld()).toMatchObject({
        selected: "carts",
        filter: "unhealthy",
      })
      held.requests[0].resolve(
        reply({ targets: [target(""), ...mixed.toReversed()] })
      )
      await advance(0)
      expect(expectCurrent()).toMatchObject({
        selected: "carts",
        filter: "unhealthy",
      })
    }
  )

  test("keeps the selection when it is followed from the page itself", async () => {
    const { next } = await open("/checker")
    clickWithMouse(row("stock"))
    await followLink("/checker?target=")
    expect(expectCurrent().selected).toBe("stock")

    await next(mixed.toReversed())
    expect(expectCurrent().selected).toBe("stock")
  })

  test("keeps the selection when the back button leads to it", async () => {
    await open("/checker?target=")
    clickWithMouse(row("fraud"))
    await openPage("Gate")
    await goBack()

    expect(window.location.search).toBe("?target=")
    expect(expectCurrent().selected).toBe("fraud")
  })

  test("keeps a name from before that is still waited for", async () => {
    const held = holdAnswers()
    const { prepare } = await open("/gate")
    prepare(() => held.program(new Request("http://checker.test")))
    await followLink(to("stock"))
    await openPage("Gate")
    await followLink("/checker?target=")
    held.requests.at(-1)!.resolve(reply({ targets: mixed }))
    await advance(0)

    expect(expectCurrent().selected).toBe("stock")
  })

  test("doesn't bring back a remembered target that is gone", async () => {
    const { prepare } = await open("/checker")
    clickWithMouse(row("stock"))
    await openPage("Gate")
    prepare(() =>
      reply({ targets: mixed.filter(({ name }) => name !== "stock") })
    )
    await followLink("/checker?target=")

    expect(expectCurrent().selected).toBe(first)
  })
})
