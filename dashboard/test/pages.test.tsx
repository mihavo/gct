import {
  cleanup,
  createEvent,
  fireEvent,
  screen,
  within,
} from "@testing-library/react"
import { beforeEach, describe, expect, onTestFinished, test, vi } from "vitest"
import {
  advance,
  followLink,
  goBack,
  goForward,
  hideTab,
  holdAnswers,
  holdStreams,
  openDashboardAt,
  openPage,
  showTab,
} from "./dashboard"
import {
  expectCurrent,
  expectOld,
  orders,
  readPage,
  reply,
  setTimeZone,
} from "./reading"
import {
  clickWithMouse,
  failure,
  filterBy,
  focused,
  mixed,
  names,
  press,
  row,
  tabStop,
  target,
} from "./toolbar"

vi.mock("@/gate/page", () => import("./stand-ins"))
vi.mock("@/tailer/page", () => import("./stand-ins"))

beforeEach(() => setTimeZone("UTC"))

async function open(
  address = "/",
  first: () => Response | Promise<Response> = () => reply()
) {
  const answers = { checker: first, gate: () => new Response("3 routes") }
  const checker = vi.fn((_: Request) => answers.checker())
  const gate = vi.fn((_: Request) => answers.gate())
  const tailer = holdStreams()
  const page = await openDashboardAt(address, {
    checker,
    gate,
    tailer: tailer.program,
  })
  return { ...page, answers, checker, gate, tailer }
}

function openedPage() {
  const heading = screen.getByRole("heading", { level: 1 })
  const current = screen
    .getAllByRole("link")
    .filter((link) => link.hasAttribute("aria-current"))
  expect(current).toHaveLength(1)
  expect(current[0].getAttribute("aria-current")).toBe("page")
  expect(current[0].textContent).toBe(heading.textContent)
  expect(screen.getAllByRole("main")).toHaveLength(1)
  return heading.textContent
}

function link(name: string) {
  return within(
    screen.getByRole("navigation", { name: "Pages" })
  ).getByRole<HTMLAnchorElement>("link", { name })
}

describe("the pages", () => {
  test.each([
    ["/", "Checker"],
    ["/checker", "Checker"],
    ["/index.html", "Checker"],
    ["/gate", "Gate"],
    ["/tailer", "Tailer"],
  ])("open at %s, also after a reload", async (address, name) => {
    await open(address)
    expect(openedPage()).toBe(name)

    cleanup()
    await open(window.location.pathname)
    expect(openedPage()).toBe(name)
  })

  test("change without loading the document again", async () => {
    await open()
    const root = document.body.firstElementChild
    const steps = window.history.length

    for (const [index, name] of ["Gate", "Tailer", "Checker"].entries()) {
      await openPage(name)
      expect(openedPage()).toBe(name)
      expect(window.location.pathname).toBe(`/${name.toLowerCase()}`)
      expect(window.history).toHaveLength(steps + index + 1)
    }
    expect(document.body.firstElementChild).toBe(root)
  })

  test("follow the back and forward buttons", async () => {
    await open()
    await openPage("Gate")
    await openPage("Tailer")

    for (const [move, name, address] of [
      [goBack, "Gate", "/gate"],
      [goBack, "Checker", "/"],
      [goForward, "Gate", "/gate"],
      [goForward, "Tailer", "/tailer"],
      [goBack, "Gate", "/gate"],
    ] as const) {
      await move()
      expect(openedPage()).toBe(name)
      expect(window.location.pathname).toBe(address)
    }
  })

  test("can change faster than any answer arrives", async () => {
    const checker = holdAnswers()
    const { tailer, openRequests } = await open("/", () =>
      checker.program(new Request("http://checker.test"))
    )

    for (const name of ["Gate", "Tailer", "Checker", "Tailer", "Gate"]) {
      fireEvent.click(link(name))
    }
    for (const name of ["Checker", "Tailer", "Checker"]) {
      fireEvent.click(link(name))
    }
    await advance(0)

    expect(openedPage()).toBe("Checker")
    expect(tailer.openStreams()).toEqual([])
    expect(openRequests()).toBe(1)
    checker.requests.at(-1)!.resolve(reply())
    await advance(0)
    expectCurrent()
  })

  test.each([
    ["ctrlKey", { ctrlKey: true }],
    ["metaKey", { metaKey: true }],
    ["shiftKey", { shiftKey: true }],
    ["altKey", { altKey: true }],
    ["the middle button", { button: 1 }],
  ])("leave a click with %s to the browser", async (_, how) => {
    await open()
    const letGo = vi.fn((event: Event) => {
      expect(event.defaultPrevented).toBe(false)
      event.preventDefault()
    })
    window.addEventListener("click", letGo)
    onTestFinished(() => window.removeEventListener("click", letGo))

    const click = createEvent.click(link("Gate"), how)
    fireEvent(link("Gate"), click)
    await advance(0)

    expect(letGo).toHaveBeenCalledOnce()
    expect(link("Gate").getAttribute("href")).toBe("/gate")
    expect(openedPage()).toBe("Checker")
    expect(window.location.pathname).toBe("/")
  })

  test("leave the focus on the link that opened them", async () => {
    await open()
    clickWithMouse(row("search"))

    for (const name of ["Gate", "Checker"]) {
      link(name).focus()
      await openPage(name)
      await advance(2000)
      expect(document.activeElement).toBe(link(name))
    }
  })
})

describe("/ and /checker", () => {
  test("are the same page with the same state", async () => {
    const { checker } = await open("/")
    clickWithMouse(row("billing"))
    filterBy("healthy")
    const before = document.querySelector("main")!.innerHTML

    await openPage("Checker")
    expect(document.querySelector("main")!.innerHTML).toBe(before)
    expect(expectCurrent().selected).toBe("billing")
    expect(checker).toHaveBeenCalledOnce()

    await openPage("Gate")
    await followLink("/")
    expect(readPage()).toMatchObject({ selected: "billing", filter: "healthy" })

    await openPage("Gate")
    await followLink("/checker")
    expect(readPage()).toMatchObject({ selected: "billing", filter: "healthy" })
  })
})

describe("only the open page", () => {
  test("asks its program", async () => {
    const { checker, gate, tailer } = await open()
    await advance(4000)
    expect([checker.mock.calls.length, gate.mock.calls.length]).toEqual([3, 0])
    expect(tailer.streams).toEqual([])

    await openPage("Gate")
    await advance(60_000)
    expect(checker).toHaveBeenCalledTimes(3)
    expect(gate).toHaveBeenCalledTimes(31)
    expect(tailer.streams).toEqual([])

    await openPage("Tailer")
    await advance(60_000)
    expect(checker).toHaveBeenCalledTimes(3)
    expect(gate).toHaveBeenCalledTimes(31)
    expect(tailer.streams).toHaveLength(1)
    expect(tailer.openStreams()).toHaveLength(1)

    await openPage("Checker")
    await advance(60_000)
    expect(checker).toHaveBeenCalledTimes(3 + 31)
    expect(gate).toHaveBeenCalledTimes(31)
    expect(tailer.streams).toHaveLength(1)
    expect(tailer.openStreams()).toEqual([])
  })

  test("asks when the dashboard is opened somewhere else", async () => {
    const { checker } = await open("/gate")
    await advance(60_000)
    expect(checker).not.toHaveBeenCalled()

    await openPage("Checker")
    expect(checker).toHaveBeenCalledOnce()
    expectCurrent()
  })

  test("asks when a tab is hidden and shown on another page", async () => {
    const { checker } = await open()
    await openPage("Gate")

    for (let time = 0; time < 3; time++) {
      await hideTab()
      await advance(10_000)
      await showTab()
      await advance(10_000)
    }
    expect(checker).toHaveBeenCalledOnce()

    await openPage("Checker")
    expect(checker).toHaveBeenCalledTimes(2)
    await advance(10_000)
    expect(checker).toHaveBeenCalledTimes(7)
  })

  test("asks for nothing when it is opened in a hidden tab", async () => {
    const { checker } = await open()
    await openPage("Gate")
    await hideTab()
    await goBack()
    await advance(10_000)
    expect(openedPage()).toBe("Checker")
    expect(checker).toHaveBeenCalledOnce()
    expectOld()

    await showTab()
    await advance(0)
    expect(checker).toHaveBeenCalledTimes(2)
    expectCurrent()
  })

  test("says that its program can't be reached", async () => {
    const { answers } = await open("/", failure)
    expect(screen.getByRole("alert").textContent).toBe("Can't reach the checker")

    await openPage("Gate")
    expect(screen.queryByRole("alert")).toBeNull()
    screen.getByText("3 routes")

    answers.gate = failure
    await advance(2000)
    screen.getByText("Can't reach the gate")
    answers.checker = () => reply()
    await openPage("Checker")
    expectCurrent()
  })
})

describe("coming back to the Checker page", () => {
  test("keeps the selection and the filter, and asks at once", async () => {
    const { answers, checker } = await open("/", () => reply({ targets: mixed }))
    filterBy("unknown")
    clickWithMouse(row("search"))
    await openPage("Gate")
    await advance(3_600_000)

    const held = holdAnswers()
    answers.checker = () => held.program(checker.mock.lastCall![0])
    await openPage("Checker")

    expect(expectOld()).toMatchObject({ selected: "search", filter: "unknown" })
    expect(held.requests).toHaveLength(1)
    held.requests[0].resolve(reply({ targets: mixed.toReversed() }))
    await advance(0)
    expect(expectCurrent()).toMatchObject({
      selected: "search",
      filter: "unknown",
    })
  })

  test("keeps a selection that the filter hides", async () => {
    await open("/", () => reply({ targets: mixed }))
    clickWithMouse(row("stock"))
    filterBy("unhealthy")

    await openPage("Tailer")
    await openPage("Checker")

    expect(expectCurrent()).toMatchObject({
      selected: "stock",
      filter: "unhealthy",
    })
    expect(names()).toEqual(["auth", "carts"])
  })

  test("leaves the list scrolled to where it was", async () => {
    await open("/", () => reply({ targets: mixed }))
    const list = screen.getByRole("region", { name: "Targets" })
    list.scrollTop = 120
    await openPage("Gate")
    await openPage("Checker")
    await advance(2000)

    expect(screen.getByRole("region", { name: "Targets" })).toBe(list)
    expect(list.scrollTop).toBe(120)
  })

  test("picks the first target when the selected one is gone", async () => {
    const { answers } = await open("/", () => reply({ targets: mixed }))
    clickWithMouse(row("stock"))
    await openPage("Gate")
    answers.checker = () =>
      reply({ targets: mixed.filter(({ name }) => name !== "stock") })
    await openPage("Checker")

    expect(expectCurrent().selected).toBe("auth")
  })

  test("asks every two seconds as before, however often it is left", async () => {
    const { checker } = await open()
    for (let time = 0; time < 5; time++) {
      await openPage("Gate")
      await openPage("Checker")
    }
    expect(checker).toHaveBeenCalledTimes(6)

    await advance(1999)
    expect(checker).toHaveBeenCalledTimes(6)
    await advance(1)
    expect(checker).toHaveBeenCalledTimes(7)
    await advance(20_000)
    expect(checker).toHaveBeenCalledTimes(17)
  })

  test("shows right ages after an hour away", async () => {
    const { answers } = await open()
    await openPage("Gate")
    await advance(3_600_000)
    answers.checker = () =>
      reply({
        now: "2026-12-28T15:02:09Z",
        targets: [{ ...orders, probed_at: "2026-12-28T15:02:06Z" }],
      })
    await openPage("Checker")

    expect(expectCurrent().rows.map(({ time }) => time)).toEqual(["3s ago"])
    await advance(1000)
    expect(expectCurrent().rows.map(({ time }) => time)).toEqual(["4s ago"])
  })

  test.each(["an answer", "a failure"])(
    "ignores %s to a request from before",
    async (what) => {
      const held = holdAnswers()
      const { answers, checker } = await open()
      answers.checker = () => held.program(checker.mock.lastCall![0])
      await advance(2000)
      await openPage("Gate")

      const answer = () =>
        what === "an answer"
          ? reply({ targets: [target("late", "unhealthy", "FAIL")] })
          : failure()
      held.requests[0].resolve(answer())
      await advance(10_000)
      await openPage("Checker")

      expect(expectOld().alert).toBe("")
      expect(names()).toEqual(["orders", "search", "billing"])
      held.requests[1].resolve(reply())
      await advance(0)
      expect(expectCurrent().alert).toBe("")
    }
  )

  test.each(["stale", "unreachable"])(
    "never makes %s rows look current",
    async (how) => {
      const { answers } = await open()
      answers.checker = how === "stale" ? () => reply({ stale: true }) : failure
      await advance(2000)
      expectOld()

      await openPage("Gate")
      const held = holdAnswers()
      answers.checker = () => held.program(new Request("http://checker.test"))
      await openPage("Checker")

      expectOld()
      held.requests[0].resolve(reply())
      await advance(0)
      expectCurrent()
    }
  )

  test("says that it's loading when there was no answer yet", async () => {
    const held = holdAnswers()
    await open("/", () => held.program(new Request("http://checker.test")))
    await openPage("Gate")
    await advance(10_000)
    await openPage("Checker")

    screen.getByText("Loading targets")
    expect(screen.queryByRole("alert")).toBeNull()
    held.requests.at(-1)!.resolve(reply())
    await advance(0)
    expectCurrent()
  })

  test("finds a list that the keyboard can still use", async () => {
    await open("/", () => reply({ targets: mixed }))
    clickWithMouse(row("carts"))
    await openPage("Gate")
    await openPage("Checker")

    expect(tabStop()).toBe("carts")
    row("carts").focus()
    press("ArrowDown")
    expect(focused()).toBe("fraud")
    expect(expectCurrent().selected).toBe("fraud")
  })

  test("doesn't take the focus from something else", async () => {
    const { answers } = await open("/", () => reply({ targets: mixed }))
    clickWithMouse(row("carts"))
    expect(focused()).toBe("carts")
    await followLink("/gate")
    link("Checker").focus()
    answers.checker = () => reply({ targets: mixed.slice(2) })
    await openPage("Checker")
    await advance(4000)

    expect(document.activeElement).toBe(link("Checker"))
    expect(expectCurrent().selected).toBe("auth")
  })
})

test("a stream stays open while its page is shown and closes with it", async () => {
  const { tailer, openRequests } = await open("/tailer")
  const [stream] = tailer.streams
  stream.send("one ")
  await advance(60_000)
  stream.send("two")
  await advance(0)
  screen.getByText("one two")
  expect(openRequests()).toBe(1)

  await openPage("Checker")

  expect(stream.isOpen()).toBe(false)
  expect(openRequests()).toBe(0)
})
