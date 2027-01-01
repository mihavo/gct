import { act, screen } from "@testing-library/react"
import { beforeEach, describe, expect, test } from "vitest"
import { mixed } from "./checker-tables"
import { advance, hideTab, openPage, showTab } from "./dashboard"
import { layOutList } from "./list-layout"
import { setTimeZone } from "./reading"
import {
  expectLost,
  failure,
  hello,
  line,
  lineOf,
  list,
  manyLines,
  missingLines,
  openTailer,
  readState,
  restarted,
  rowElements,
  rows,
  say,
} from "./tailer"
import {
  choice,
  choices,
  filterBy,
  lineCount,
  switchChoice,
  textFilter,
} from "./tailer-filters"
import { openedLines, roundButtons, toggleRound } from "./tailer-rounds"

const rowHeight = 22
const shownHeight = 220

beforeEach(() => setTimeZone("UTC"))

function layOut(element: HTMLElement) {
  let position = 0
  const isHidden = () =>
    element.closest("[hidden], [style*='display: none']") !== null
  const end = () => Math.max(0, element.scrollHeight - element.clientHeight)
  element.getBoundingClientRect = () => {
    const bannerHeight = readState().alerts.length > 0 ? 36 : 0
    return new DOMRect(0, isHidden() ? 0 : 100 + bannerHeight)
  }
  Object.defineProperties(element, {
    clientHeight: { get: () => (isHidden() ? 0 : shownHeight) },
    scrollHeight: {
      get: () => {
        const lines = element.querySelectorAll("li, li > div").length
        return isHidden() ? 0 : Math.max(shownHeight, lines * rowHeight)
      },
    },
    scrollTop: {
      get: () => (isHidden() ? 0 : Math.min(position, end())),
      set: (value: number) => {
        if (!isHidden()) {
          position = Math.max(0, Math.min(value, end()))
        }
      },
    },
  })
  function scrollTo(top: number) {
    act(() => {
      element.scrollTop = top
      element.dispatchEvent(new Event("scroll"))
    })
  }
  return { element, end, scrollTo }
}

async function openScrolledUp(...events: string[]) {
  const page = await openTailer()
  await say(page.streams[0], hello(), ...events)
  const layout = layOut(list()!)
  layout.scrollTo(layout.end())
  layout.scrollTo(44)
  return { ...page, ...layout }
}

function button() {
  return screen.queryByRole("button", { name: /new lines?$/ })
}

function newLines() {
  return button()?.textContent
}

function jump() {
  act(() => button()!.click())
}

function numbers(from: number, to: number) {
  return Array.from(
    { length: to - from + 1 },
    (_, index) => `gate line ${from + index}`
  )
}

function table(from: number, texts = mixed) {
  return texts
    .map((text, index) => line(from + index, text, { source: "checker" }))
    .join("")
}

describe("while scrolled up", () => {
  test("new lines wait and are counted, and the button shows them", async () => {
    const { streams, element, end } = await openScrolledUp(manyLines(1, 50))
    expect(button()).toBeNull()
    await say(streams[0], manyLines(51, 51))
    expect(newLines()).toBe("1 new line")
    await say(streams[0], manyLines(52, 88))
    expect(newLines()).toBe("38 new lines")
    expect(rows()).toEqual(numbers(1, 50))
    expect(element.scrollTop).toBe(44)
    expect(lineCount()).toBe("50 lines, keeps the latest 2,000")

    act(() => button()!.focus())
    jump()
    expect(button()).toBeNull()
    expect(rows()).toEqual(numbers(1, 88))
    expect(element.scrollTop).toBe(end())
    expect(document.activeElement).toBe(element)

    await say(streams[0], manyLines(89, 90))
    expect(rows()).toEqual(numbers(1, 90))
    expect(element.scrollTop).toBe(end())
  })

  test("the button works before the event of a scroll has come", async () => {
    const { streams, element, end, scrollTo } = await openScrolledUp(
      manyLines(1, 50)
    )
    scrollTo(300)
    await say(streams[0], manyLines(51, 60))
    element.scrollTop = 44
    jump()
    expect(element.scrollTop).toBe(end())
    act(() => void element.dispatchEvent(new Event("scroll")))
    await say(streams[0], manyLines(61, 62))
    expect(button()).toBeNull()
    expect(rows()).toEqual(numbers(1, 62))
    expect(element.scrollTop).toBe(end())
  })

  test("only the button moves the focus, also if a click doesn't focus it", async () => {
    const { streams, element, end, scrollTo } = await openScrolledUp(
      manyLines(1, 50)
    )
    await say(streams[0], manyLines(51, 60))
    expect(document.activeElement).toBe(document.body)
    jump()
    expect(document.activeElement).toBe(element)

    element.blur()
    scrollTo(44)
    await say(streams[0], manyLines(61, 70))
    scrollTo(end())
    expect(button()).toBeNull()
    expect(document.activeElement).toBe(document.body)

    textFilter().focus()
    scrollTo(44)
    await say(streams[0], manyLines(71, 80))
    scrollTo(end())
    expect(rows()).toEqual(numbers(1, 80))
    expect(document.activeElement).toBe(textFilter())
  })

  test("reaching the end by hand does the same", async () => {
    const { streams, element, end, scrollTo } = await openScrolledUp(
      manyLines(1, 50)
    )
    await say(streams[0], manyLines(51, 60))
    scrollTo(end() - 5)
    expect(newLines()).toBe("10 new lines")
    scrollTo(end() - 4)
    expect(button()).toBeNull()
    expect(rows()).toEqual(numbers(1, 60))
    expect(element.scrollTop).toBe(end())
  })

  test("no line drops off until the jump", async () => {
    const { streams } = await openScrolledUp(manyLines(1, 2000))
    await say(streams[0], manyLines(2001, 2300))
    expect(rows()).toEqual(numbers(1, 2000))
    expect(newLines()).toBe("300 new lines")
    jump()
    expect(rows()).toEqual(numbers(301, 2300))
  })

  test("the page stays as it is through a loss and a restart", async () => {
    const { streams, element } = await openScrolledUp(
      manyLines(1, 49),
      line(50, "hidden", { source: "checker" })
    )
    await switchChoice("checker")
    const before = element.innerHTML
    streams[0].end()
    await advance(0)
    expectLost()
    expect(element.innerHTML).toBe(before)

    await advance(2000)
    await say(
      streams[1],
      hello({ run: "b", sources: ["gate", "a-much-longer-name"] }),
      lineOf("b", 1, "new")
    )
    expect(readState().header).toMatch(/^Live, 2 sources/)
    expect(choice("a-much-longer-name")).toBeDefined()
    expect(element.innerHTML).toBe(before)
    expect(element.scrollTop).toBe(44)
    expect(lineCount()).toBe("49 of 50 lines, keeps the latest 2,000")
    expect(newLines()).toBe("1 new line")

    jump()
    expect(rows().slice(-3)).toEqual(["checker hidden", restarted, "gate new"])
  })

  test.each([
    ["a hidden tab", hideTab, showTab],
    ["another page", () => openPage("Checker"), () => openPage("Tailer")],
  ])("%s changes nothing, and missed lines wait", async (_, leave, comeBack) => {
    const { streams, element } = await openScrolledUp(manyLines(1, 50))
    await say(streams[0], manyLines(51, 52))
    await leave()
    await advance(60_000)
    await comeBack()
    await say(streams[1], hello(), manyLines(53, 60))
    expect(rows()).toEqual(numbers(1, 50))
    expect(element.scrollTop).toBe(44)
    expect(newLines()).toBe("10 new lines")
  })
})

describe("the text stays where it is on the screen", () => {
  async function openLost() {
    const page = await openScrolledUp(manyLines(1, 50))
    const { element } = page
    const place = () => element.getBoundingClientRect().top - element.scrollTop
    const before = place()
    page.answers.tailer = failure
    page.streams[0].end()
    await advance(0)
    expectLost()
    const expectSame = () => {
      expect(element.clientHeight).toBeGreaterThan(0)
      expect(place()).toBe(before)
    }
    expectSame()
    return { ...page, expectSame }
  }

  test("through a loss, other pages and a new connection", async () => {
    const { answers, hold, streams, expectSame } = await openLost()
    for (let time = 0; time < 3; time++) {
      await openPage("Checker")
      await advance(5000)
      await openPage("Tailer")
      expectSame()
      await advance(5000)
      expectLost()
      expectSame()
    }
    answers.tailer = hold
    await advance(2000)
    await say(streams[1], hello())
    expect(readState().alerts).toEqual([])
    expectSame()
  })

  test("when the connection comes back while nothing matches", async () => {
    const { answers, hold, streams, expectSame } = await openLost()
    await filterBy("refunds")
    answers.tailer = hold
    await advance(2000)
    await say(streams[1], hello())
    expect(readState().alerts).toEqual([])
    await filterBy("")
    expectSame()
  })
})

describe("more than 2,000 waiting lines", () => {
  test("leave a row that says how many are missing", async () => {
    const { streams } = await openScrolledUp(manyLines(1, 50))
    await say(streams[0], manyLines(51, 2050))
    expect(newLines()).toBe("2,000 new lines")
    await say(streams[0], manyLines(2051, 2060))
    await say(streams[0], manyLines(2061, 2170))
    expect(newLines()).toBe("2,000 new lines")
    expect(rows()).toEqual(numbers(1, 50))
    jump()
    expect(rows()).toEqual(["120 lines are missing", ...numbers(171, 2170)])
  })

  test("add up with what the tailer reports among them", async () => {
    const { streams } = await openScrolledUp(manyLines(1, 50))
    await say(streams[0], missingLines(5), manyLines(56, 65), missingLines(7))
    await say(streams[0], manyLines(73, 2062))
    expect(newLines()).toBe("2,000 new lines")
    await say(streams[0], manyLines(2063, 2072))
    jump()
    expect(rows()).toEqual(["22 lines are missing", ...numbers(73, 2072)])
  })

  test("add up with a dashed row that was already at the end", async () => {
    const first = manyLines(1, 50) + missingLines(5)
    const { streams } = await openScrolledUp(first)
    await say(streams[0], manyLines(56, 2057))
    expect(rows().at(-1)).toBe("5 lines are missing")
    jump()
    expect(rows()).toEqual(["7 lines are missing", ...numbers(58, 2057)])
  })

  test("with a restart among the dropped ones say only that", async () => {
    const { streams } = await openScrolledUp(manyLines(1, 50))
    await say(streams[0], hello({ run: "b" }), manyLines(1, 2100))
    jump()
    expect(rows()).toEqual([restarted, ...numbers(101, 2100)])
  })
})

test("a gap stands at its place among the waiting lines", async () => {
  const { streams } = await openScrolledUp(manyLines(1, 50))
  await say(
    streams[0],
    manyLines(51, 52),
    missingLines(3),
    manyLines(56, 57)
  )
  expect(rows()).toEqual(numbers(1, 50))
  expect(newLines()).toBe("4 new lines")
  jump()
  expect(rows()).toEqual([
    ...numbers(1, 52),
    "3 lines are missing",
    ...numbers(56, 57),
  ])
})

describe("a round that was open when someone scrolled up", () => {
  const start = manyLines(1, 50) + table(51, mixed.slice(0, 4))

  test("grows only on the jump, and stays opened", async () => {
    const { streams } = await openScrolledUp(start)
    toggleRound()
    await say(streams[0], table(55, mixed.slice(4)))
    expect(newLines()).toBe("6 new lines")
    expect(roundButtons()[0].textContent).toBe("checker round at 16:02:06")
    expect(openedLines(rowElements().at(-1)!)).toEqual(mixed.slice(0, 4))
    jump()
    expect(openedLines(rowElements().at(-1)!)).toEqual(mixed)
    expect(rows()).toHaveLength(51)
  })

  test("doesn't get lines from behind a gap", async () => {
    const { streams } = await openScrolledUp(start)
    await say(streams[0], missingLines(1), table(56, mixed.slice(5)))
    jump()
    expect(rows().slice(50)).toEqual([
      "checker round at 16:02:06",
      "1 line is missing",
      ...mixed.slice(5).map((text) => `checker ${text}`),
    ])
  })
})

describe("filters while scrolled up", () => {
  test("change the count, which counts lines and not rows", async () => {
    const { streams } = await openScrolledUp(manyLines(1, 50))
    await say(streams[0], table(51), manyLines(61, 63))
    expect(newLines()).toBe("13 new lines")
    await switchChoice("checker")
    expect(newLines()).toBe("3 new lines")
    await switchChoice("No level")
    expect(button()).toBeNull()
    await switchChoice("checker", "No level")
    await filterBy("orders")
    expect(newLines()).toBe("1 new line")
    await filterBy("not ok")
    expect(newLines()).toBe("10 new lines")
    await filterBy("refunds")
    expect(button()).toBeNull()
  })

  test("count only new lines of a round that was there before", async () => {
    const first = manyLines(1, 50) + table(51, mixed.slice(0, 9))
    const { streams } = await openScrolledUp(first)
    await say(streams[0], table(60, mixed.slice(9)))
    await filterBy("not ok")
    expect(rows()).toEqual([])
    expect(newLines()).toBe("1 new line")
    jump()
    expect(rows()).toEqual(["checker round at 16:02:06, 6 of 7 not ok"])
  })

  test("the button also works when only waiting lines match", async () => {
    const { streams, element, end } = await openScrolledUp(manyLines(1, 50))
    await say(streams[0], line(51, "refunds"))
    await filterBy("refunds")
    expect(element.hidden).toBe(true)
    act(() => button()!.focus())
    jump()
    expect(rows()).toEqual(["gate refunds"])
    expect(document.activeElement).toBe(element)
    await filterBy("")
    expect(element.scrollTop).toBe(end())
  })

  test.each([
    ["nothing", ""],
    ["only a dashed row", missingLines(5)],
  ])("a filter that leaves %s keeps the place", async (_, gap) => {
    const { streams, element } = await openScrolledUp(
      manyLines(1, 50) + gap + manyLines(56, 60)
    )
    const before = element.innerHTML
    await say(streams[0], manyLines(61, 62))
    await filterBy("refunds")
    expect(rows()).toHaveLength(gap ? 1 : 0)
    element.scrollTop = 0
    element.dispatchEvent(new Event("scroll"))
    await say(streams[0], manyLines(63, 64))
    await filterBy("")
    expect(element.innerHTML).toBe(before)
    expect(element.scrollTop).toBe(44)
    expect(newLines()).toBe("4 new lines")
  })

  test("a filter that leaves too few lines to scroll shows new ones", async () => {
    const { streams } = await openScrolledUp(manyLines(1, 50))
    await say(streams[0], manyLines(51, 52))
    await filterBy("line 5")
    expect(button()).toBeNull()
    expect(rows()).toEqual(["gate line 5", ...numbers(50, 52)])
  })
})

test("opening a round at the end isn't scrolling up", async () => {
  const page = await openTailer()
  await say(page.streams[0], hello(), manyLines(1, 50), table(51))
  const { element, end, scrollTo } = layOut(list()!)
  scrollTo(end())
  toggleRound()
  expect(element.scrollTop).toBeLessThan(end())
  scrollTo(element.scrollTop + 40)
  await say(page.streams[0], manyLines(61, 61))
  expect(button()).toBeNull()
  expect(rows().at(-1)).toBe("gate line 61")
  expect(element.scrollTop).toBe(end())
})

test("a filter that leaves the page exactly at the end makes it follow", async () => {
  const page = await openTailer()
  const texts = Array.from({ length: 50 }, (_, index) =>
    line(index + 1, `${index < 20 ? "match" : "other"} ${index + 1}`)
  )
  await say(page.streams[0], hello(), ...texts)
  const { element, end, scrollTo } = layOutList(list()!)
  scrollTo(end())
  scrollTo(20 * 22 + 16 - 300)
  await say(page.streams[0], line(51, "match new"))
  expect(newLines()).toBe("1 new line")
  await filterBy("match")
  expect(button()).toBeNull()
  expect(rows()).toHaveLength(21)
  await say(page.streams[0], line(52, "match newer"))
  expect(rows()).toHaveLength(22)
  expect(element.scrollTop).toBe(end())
})

describe("a source that comes back while scrolled up", () => {
  async function openWithoutChecker(hidden: string[]) {
    const page = await openTailer()
    const old = line(41, "old", { source: "checker" })
    await say(page.streams[0], hello(), manyLines(1, 40), old)
    await switchChoice(...hidden)
    page.streams[0].end()
    await advance(2000)
    const gate = hello({ run: "b", sources: ["gate"] })
    await say(page.streams[1], gate, lineOf("b", 1, "two"))
    const { element, end, scrollTo } = layOutList(list()!)
    scrollTo(end())
    scrollTo(end() - 100)
    const before = element.innerHTML
    page.streams[1].end()
    await advance(2000)
    await say(page.streams[2], hello({ run: "c" }), lineOf("c", 1, "three"))
    expect(element.innerHTML).toBe(before)
    expect(rows()).toContain("checker old")
    return page
  }

  test("can be hidden at once", async () => {
    await openWithoutChecker([])
    await switchChoice("checker")
    expect(rows()).not.toContain("checker old")
    expect(newLines()).toBe("1 new line")
  })

  test("and was hidden before goes only when a filter changes", async () => {
    await openWithoutChecker(["checker"])
    expect(choices("Sources")[1]).toMatch(/^checker.* off$/)
    await switchChoice("ERROR")
    expect(rows()).not.toContain("checker old")
    await switchChoice("checker")
    expect(rows()).toContain("checker old")
  })
})
