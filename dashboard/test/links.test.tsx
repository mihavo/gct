import { cleanup, createEvent, fireEvent, screen, within } from "@testing-library/react"
import { beforeEach, describe, expect, onTestFinished, test, vi } from "vitest"
import {
  advance,
  goBack,
  goForward,
  holdStreams,
  openDashboardAt,
  openPage,
} from "./dashboard"
import * as gate from "./gate"
import {
  expectCurrent,
  expectOld,
  readPage,
  readable,
  reply,
  setTimeZone,
} from "./reading"
import { hello, line, rows, say } from "./tailer"
import {
  choices,
  filterBy as filterLines,
  switchChoice,
  textFilter,
} from "./tailer-filters"
import { clickWithMouse, failure, filterBy, mixed, row, target } from "./toolbar"

beforeEach(() => setTimeZone("UTC"))

const oddNames = [
  "orders 2",
  " orders",
  "a&text=b&target=stock",
  "#1",
  "100%",
  "%73tock",
  "c++",
  "a=b?c/d",
  '"quoted"',
  "\u03b3\u03c1\u03b1\u03bc\u03bc\u03ae",
  "\ud83d\udc1d",
]

const lines = [
  "2026/12/29 14:02:07 WARN route is unhealthy route=orders",
  "2026/12/29 14:02:08 INFO request route=stock",
]

type Answer = () => Response

async function open(
  address: string,
  { checker, routes }: { checker?: Answer; routes?: Answer } = {}
) {
  const answers = {
    checker: checker ?? (() => reply({ targets: mixed })),
    gate: routes ?? (() => gate.gateReply()),
  }
  const tailer = holdStreams()
  await openDashboardAt(address, {
    checker: () => answers.checker(),
    gate: () => answers.gate(),
    tailer: tailer.program,
  })
  return {
    answers,
    connect: () => say(tailer.openStreams()[0], hello()),
    sendLines: () =>
      say(
        tailer.openStreams()[0],
        hello(),
        ...lines.map((text, index) => line(index + 1, text))
      ),
  }
}

type Label = "Show in Tailer" | "Show in Checker"

function link(label: Label) {
  return screen.getByRole<HTMLAnchorElement>("link", { name: label })
}

function closedButton(label: Label) {
  return screen.getByRole<HTMLButtonElement>("button", {
    name: new RegExp(`^${label}`),
  })
}

async function follow(label: Label) {
  if (fireEvent.click(link(label))) {
    throw new Error(`"${label}" loads the document again`)
  }
  await advance(0)
}

function expectClosed(label: Label, reason: string) {
  const button = closedButton(label)
  const page = document.body.innerHTML
  const address = window.location.href
  const steps = window.history.length

  expect(screen.queryByRole("link", { name: new RegExp(label) })).toBeNull()
  expect(readable(button).textContent).toBe(`${label} ${reason}`)
  expect(button.matches(":disabled")).toBe(true)
  button.focus()
  expect(document.activeElement).toBe(document.body)
  button.click()
  for (const element of [button, ...button.children]) {
    fireEvent.click(element)
    fireEvent.keyDown(element, { key: "Enter" })
    fireEvent.keyUp(element, { key: " " })
  }

  expect(document.body.innerHTML).toBe(page)
  expect(window.location.href).toBe(address)
  expect(window.history).toHaveLength(steps)
}

const links = [
  ["/checker?target=stock", "Show in Tailer", "/tailer?text=stock"],
  ["/gate?route=stock", "Show in Tailer", "/tailer?text=stock"],
  ["/gate?route=stock", "Show in Checker", "/checker?target=stock"],
] as const

describe.each(links)("on %s, '%s'", (address, label, destination) => {
  test("opens the other page without loading the document again", async () => {
    const { sendLines } = await open(address)
    const steps = window.history.length
    await follow(label)

    expect(window.location.pathname + window.location.search).toBe(destination)
    expect(window.history).toHaveLength(steps + 1)
    if (label === "Show in Tailer") {
      await sendLines()
      expect(textFilter().value).toBe("stock")
      expect(rows()).toHaveLength(1)
    } else {
      expect(expectCurrent().selected).toBe("stock")
    }
  })

  test.each([
    ["ctrlKey", { ctrlKey: true }],
    ["metaKey", { metaKey: true }],
    ["shiftKey", { shiftKey: true }],
    ["the middle button", { button: 1 }],
  ])("leaves a click with %s to the browser", async (_, how) => {
    await open(address)
    const letGo = vi.fn((event: Event) => {
      expect(event.defaultPrevented).toBe(false)
      event.preventDefault()
    })
    window.addEventListener("click", letGo)
    onTestFinished(() => window.removeEventListener("click", letGo))

    expect(link(label).getAttribute("href")).toBe(destination)
    fireEvent(link(label), createEvent.click(link(label), how))
    await advance(0)

    expect(letGo).toHaveBeenCalledOnce()
    expect(window.location.pathname + window.location.search).toBe(address)
  })

  test("can be reached with the keyboard", async () => {
    await open(address)
    link(label).focus()
    expect(document.activeElement).toBe(link(label))
    expect(link(label).tabIndex).toBe(0)
  })

  test("still works while the data is old", async () => {
    const { answers } = await open(address)
    answers.checker = failure
    answers.gate = gate.failure
    await advance(2000)
    if (address.startsWith("/gate")) {
      gate.expectUnreachableWithRows()
    } else {
      expectOld()
    }
    answers.checker = () => reply({ targets: mixed })

    await follow(label)
    expect(window.location.pathname + window.location.search).toBe(destination)
  })
})

describe("names arrive unchanged", () => {
  test.each(oddNames)("%j", async (name) => {
    const { sendLines } = await open("/gate", {
      checker: () => reply({ targets: [...mixed, target(name)] }),
      routes: () => gate.gateReply([gate.route("auth"), gate.route(name)]),
    })
    clickWithMouse(gate.row(name))
    await follow("Show in Checker")
    expect(expectCurrent().selected).toBe(name)

    await follow("Show in Tailer")
    await sendLines()
    expect(textFilter().value).toBe(name)

    await goBack()
    await goBack()
    expect(gate.expectCurrent().selected).toBe(name)
    await follow("Show in Tailer")
    expect(textFilter().value).toBe(name)
  })
})

describe("the link follows the selection", () => {
  test("on the Checker page", async () => {
    await open("/checker?target=stock")
    clickWithMouse(row("carts"))
    expect(link("Show in Tailer").getAttribute("href")).toBe(
      "/tailer?text=carts"
    )
  })

  test("on the Gate page", async () => {
    await open("/gate?route=stock")
    clickWithMouse(gate.row("orders"))
    expect(link("Show in Checker").getAttribute("href")).toBe(
      "/checker?target=orders"
    )
    expect(link("Show in Tailer").getAttribute("href")).toBe(
      "/tailer?text=orders"
    )
  })
})

describe("a page that can't be opened", () => {
  test("'Show in Tailer' says that the tailer isn't set up", async () => {
    await openDashboardAt("/checker", {
      checker: () => reply(),
      gate: () => gate.gateReply(),
    })
    expectClosed("Show in Tailer", "Not set up")
    await openPage("Gate")
    expectClosed("Show in Tailer", "Not set up")
    link("Show in Checker")
  })

  test("'Show in Checker' says that there is no target", async () => {
    const { answers } = await open("/gate", {
      routes: () =>
        gate.gateReply([gate.route("orders", { health: "no_target" })]),
    })
    expectClosed("Show in Checker", "No target")
    link("Show in Tailer")

    answers.gate = gate.failure
    await advance(2000)
    gate.expectUnreachableWithRows()
    expectClosed("Show in Checker", "Had no target")
    link("Show in Tailer")

    answers.gate = () => gate.gateReply([gate.route("orders")])
    await advance(2000)
    link("Show in Checker")
  })

  test.each(["healthy", "unhealthy", "unknown"])(
    "'Show in Checker' works for a route that is %s",
    async (health) => {
      const handling =
        health === "unhealthy"
          ? { handling: "turned_away", reason: "unhealthy" }
          : {}
      await open("/gate", {
        routes: () =>
          gate.gateReply([gate.route("orders", { health, ...handling })]),
      })
      link("Show in Checker")
    }
  )

  test.each(["unknown", "no_target"])(
    "'Show in Checker' works on a gate without a checker, with health %s",
    async (health) => {
      await open("/gate", {
        routes: () =>
          gate.gateReply([gate.route("stock", { health })], {
            checker: "not_used",
          }),
      })
      await follow("Show in Checker")
      expect(expectCurrent().selected).toBe("stock")
    }
  )
})

describe("the name", () => {
  test("wins over the remembered selection, but not the filter", async () => {
    await open("/checker")
    clickWithMouse(row("carts"))
    filterBy("unhealthy")
    await openPage("Gate")
    clickWithMouse(gate.row("stock"))
    await follow("Show in Checker")

    expect(expectCurrent()).toMatchObject({
      selected: "stock",
      filter: "unhealthy",
    })
  })

  test("wins over the remembered text, but not the other filters", async () => {
    const { connect, sendLines } = await open("/tailer")
    await sendLines()
    await filterLines("something else")
    await switchChoice("checker", "WARN")
    const remembered = [choices("Sources"), choices("Levels")]

    await openPage("Checker")
    clickWithMouse(row("stock"))
    await follow("Show in Tailer")
    await connect()
    expect(textFilter().value).toBe("stock")
    expect(rows()).toHaveLength(1)
    expect([choices("Sources"), choices("Levels")]).toEqual(remembered)

    await openPage("Gate")
    clickWithMouse(gate.row("orders"))
    await follow("Show in Tailer")
    await connect()
    expect(textFilter().value).toBe("orders")
    expect(rows()).toEqual([])
    screen.getByText("No lines match these filters")
  })
})

describe("the back button", () => {
  test("leads to the selection and filter from before", async () => {
    await open("/checker")
    clickWithMouse(row("stock"))
    filterBy("healthy")
    await follow("Show in Tailer")
    await goBack()
    expect(window.location.pathname).toBe("/checker")
    expect(readPage()).toMatchObject({ selected: "stock", filter: "healthy" })

    await openPage("Gate")
    clickWithMouse(gate.row("orders"))
    gate.filterBy("turned away")
    for (const label of ["Show in Checker", "Show in Tailer"] as const) {
      await follow(label)
      await goBack()
      expect(gate.expectCurrent()).toMatchObject({
        selected: "orders",
        filter: "turned away",
      })
    }
  })

  test("selects the name in the address again", async () => {
    const { sendLines } = await open("/gate")
    clickWithMouse(gate.row("stock"))
    await follow("Show in Checker")
    clickWithMouse(row("carts"))
    await follow("Show in Tailer")
    await sendLines()
    await filterLines("something else")

    await goBack()
    expect(window.location.search).toBe("?target=stock")
    expect(expectCurrent().selected).toBe("stock")
    await goForward()
    expect(textFilter().value).toBe("carts")
  })
})

test("no page says 'Soon'", async () => {
  for (const address of ["/checker", "/gate", "/tailer"]) {
    await openDashboardAt(address, { checker: () => reply() })
    expect(document.body.textContent).not.toContain("Soon")
    within(screen.getByRole("navigation", { name: "Pages" })).getByText("Gate")
    cleanup()
  }
})
