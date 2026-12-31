import { act, screen } from "@testing-library/react"
import { beforeEach, describe, expect, test } from "vitest"
import {
  advance,
  goBack,
  goForward,
  holdStreams,
  openDashboardAt,
  openPage,
} from "./dashboard"
import * as gate from "./gate"
import { layOutList } from "./list-layout"
import { expectCurrent, reply, setTimeZone } from "./reading"
import {
  createDice,
  expectLost,
  failure as tailerFailure,
  hello,
  line,
  list,
  manyLines,
  rows,
  say,
} from "./tailer"
import {
  choices,
  filterBy as filterLines,
  switchChoice,
  textFilter,
} from "./tailer-filters"
import { clickWithMouse, mixed, row, target } from "./toolbar"

beforeEach(() => setTimeZone("UTC"))

type Label = "Show in Tailer" | "Show in Checker"

function link(label: Label) {
  return screen.getByRole<HTMLAnchorElement>("link", { name: label })
}

async function follow(label: Label) {
  act(() => link(label).click())
  await advance(0)
}

async function open(address: string, targets = mixed) {
  const tailer = holdStreams()
  const answers = {
    checker: () => reply({ targets }),
    gate: () => gate.gateReply(),
    tailer: tailer.program as (request: Request) => Response,
  }
  await openDashboardAt(address, {
    checker: () => answers.checker(),
    gate: () => answers.gate(),
    tailer: (request) => answers.tailer(request),
  })
  return {
    answers,
    send: (...events: string[]) =>
      say(tailer.openStreams()[0], hello(), ...events),
  }
}

const pieces = [
  ..."aB1 +&#%=?/\\\"'<>;:.,@~^|{}[]",
  "%2B",
  "%",
  "&text=",
  "&target=",
  "\u00a0",
  "\u00e5",
  "e\u0301",
  "\u05d0",
  "\u4e2d",
  "\ud83d\udc69\u200d\ud83d\udcbb",
]

function makeNames(roll: (sides: number) => number) {
  const names = new Set(["x".repeat(3000)])
  while (names.size < 8) {
    const length = 1 + roll(8)
    const parts = Array.from({ length }, () => pieces[roll(pieces.length)])
    names.add(["", " "][roll(2)] + parts.join("") + "z")
  }
  return [...names]
}

type PageName = "Checker" | "Gate" | "Tailer"

test.each([1, 2, 3, 4, 5, 6])(
  "any order of links, selections and filters shows what it should, %i",
  async (seed) => {
    const roll = createDice(seed)
    const names = makeNames(roll)
    const { answers, send } = await open(
      "/checker",
      names.map((name) => target(name))
    )
    answers.gate = () => gate.gateReply(names.map((name) => gate.route(name)))
    const shown = {
      Checker: names[1],
      Gate: names[2],
      Tailer: "",
      hidden: [] as string[],
    }
    const steps: { page: PageName; name?: string }[] = [{ page: "Checker" }]
    let at = 0

    function arrive(index: number) {
      at = index
      const { page, name } = steps[at]
      shown[page] = name ?? shown[page]
    }

    function leaveTo(page: PageName, name?: string) {
      steps.splice(at + 1, Infinity, { page, name })
      arrive(at + 1)
    }

    function select(name: string) {
      const page = steps[at].page as "Checker" | "Gate"
      clickWithMouse(page === "Gate" ? gate.row(name) : row(name))
      shown[page] = name
    }

    function check() {
      const { page } = steps[at]
      expect(window.location.pathname).toBe(`/${page.toLowerCase()}`)
      if (page === "Tailer") {
        expect(textFilter().value).toBe(shown.Tailer)
        const off = [...choices("Sources"), ...choices("Levels")]
          .filter((text) => text.endsWith(" off"))
          .map((text) => ["checker", "WARN"].find((name) => text.startsWith(name)))
        expect(off.toSorted()).toEqual(shown.hidden.toSorted())
      } else {
        const region = page === "Gate" ? "Selected route" : "Selected target"
        const name = screen
          .getByRole("region", { name: region })
          .querySelector("h2, p")!.textContent
        expect(name).toBe(shown[page])
      }
    }

    select(names[1])
    await openPage("Gate")
    leaveTo("Gate")
    select(names[2])
    await openPage("Tailer")
    leaveTo("Tailer")
    await send(line(1, "one"))

    for (let turn = 0; turn < 60; turn++) {
      const { page } = steps[at]
      const choice = roll(8)
      if (choice < 2 && at > 0) {
        await goBack()
        arrive(at - 1)
      } else if (choice === 2 && at < steps.length - 1) {
        await goForward()
        arrive(at + 1)
      } else if (choice === 3) {
        const others = (["Checker", "Gate", "Tailer"] as const).filter(
          (other) => other !== page
        )
        const next = others[roll(2)]
        await openPage(next)
        leaveTo(next)
      } else if (page === "Tailer" && choice < 6) {
        const text = ["", "typed", names[roll(names.length)]][roll(3)]
        await filterLines(text)
        shown.Tailer = text
      } else if (page === "Tailer") {
        const name = ["checker", "WARN"][roll(2)]
        await switchChoice(name)
        shown.hidden = shown.hidden.includes(name)
          ? shown.hidden.filter((other) => other !== name)
          : [...shown.hidden, name]
      } else if (choice < 6) {
        select(names[roll(names.length)])
      } else {
        const next = page === "Gate" && roll(2) === 0 ? "Checker" : "Tailer"
        const name = shown[page]
        await follow(`Show in ${next}`)
        leaveTo(next, name)
      }
      check()
    }
  }
)

describe("a link that has the focus", () => {
  test("keeps it while the route's health changes and the data gets old", async () => {
    const { answers } = await open("/gate?route=stock")
    const next = async (answer: () => Response) => {
      answers.gate = answer
      await advance(2000)
    }
    const withHealth = (health: string) => () =>
      gate.gateReply([gate.route("auth"), gate.route("stock", { health })])

    const toChecker = link("Show in Checker")
    toChecker.focus()
    for (const answer of [withHealth("unknown"), gate.failure, withHealth("healthy")]) {
      await next(answer)
      expect(document.activeElement).toBe(toChecker)
    }

    const toTailer = link("Show in Tailer")
    toTailer.focus()
    for (const health of ["no_target", "healthy"]) {
      await next(withHealth(health))
      expect(document.activeElement).toBe(toTailer)
      expect(screen.queryByRole("link", { name: "Show in Checker" }) === null).toBe(
        health === "no_target"
      )
    }
  })
})

describe("when the selected one is removed from the config", () => {
  test("the links lead to the one that is selected now", async () => {
    const { answers } = await open("/gate?route=stock")
    answers.gate = () => gate.gateReply([gate.route("a b"), gate.route("orders")])
    await advance(2000)
    await follow("Show in Tailer")
    expect(window.location.search).toBe("?text=a+b")

    await openPage("Checker")
    clickWithMouse(row("stock"))
    answers.checker = () => reply({ targets: [target("c&d")] })
    await advance(2000)
    expect(expectCurrent().selected).toBe("c&d")
    await follow("Show in Tailer")
    expect(new URL(window.location.href).searchParams.get("text")).toBe("c&d")
  })
})

describe("a link to the Tailer page", () => {
  const newLines = () => screen.queryByRole("button", { name: /new lines?$/ })
  const texts = line(1, "about stock") + line(2, "about orders")

  test("filters the lines from before while the tailer can't be reached", async () => {
    const { answers, send } = await open("/tailer?text=orders")
    await send(texts)
    await openPage("Checker")
    clickWithMouse(row("stock"))
    answers.tailer = tailerFailure
    await follow("Show in Tailer")
    await advance(6000)

    expectLost()
    expect(textFilter().value).toBe("stock")
    expect(rows()).toEqual(["gate about stock"])
  })

  test("loses no line that waited while it was scrolled up", async () => {
    const { send } = await open("/tailer")
    await send(manyLines(1, 50))
    const { scrollTo, end } = layOutList(list()!)
    scrollTo(end())
    scrollTo(end() - 100)
    await send(line(51, "about stock"))
    expect(newLines()?.textContent).toBe("1 new line")
    await openPage("Gate")
    clickWithMouse(gate.row("stock"))
    await follow("Show in Tailer")
    await send(line(52, "about orders"))
    expect(textFilter().value).toBe("stock")

    await filterLines("")
    act(() => newLines()?.click())
    await advance(100)
    expect(rows()).toHaveLength(52)
    expect(rows().slice(-2)).toEqual(["gate about stock", "gate about orders"])
  })
})

test("without a gate, the Checker page still leads to the Tailer page", async () => {
  const tailer = holdStreams()
  await openDashboardAt("/checker?target=stock", {
    checker: () => reply({ targets: mixed }),
    tailer: tailer.program,
  })
  await follow("Show in Tailer")
  await say(tailer.openStreams()[0], hello())
  expect(textFilter().value).toBe("stock")
  await goBack()
  expect(expectCurrent().selected).toBe("stock")
})
