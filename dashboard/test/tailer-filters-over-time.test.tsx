import { act, screen } from "@testing-library/react"
import { beforeEach, describe, expect, test, vi } from "vitest"
import { advance, followLink, goBack, openPage } from "./dashboard"
import { setTimeZone } from "./reading"
import {
  hello,
  line,
  lineOf,
  list,
  manyLines,
  missing,
  openTailer,
  readState,
  restarted,
  rows,
  say,
  timeAt,
} from "./tailer"
import {
  choice,
  choices,
  filterBy,
  lineCount,
  rowsWith,
  switchChoice,
  textFilter,
} from "./tailer-filters"

beforeEach(() => setTimeZone("UTC"))

async function show(...events: string[]) {
  const page = await openTailer()
  await say(page.streams[0], hello(), ...events)
  return page
}

function clearButton() {
  return screen.getByRole("button", { name: "Clear filters" })
}

test("letters whose capitals are longer are found from both sides", async () => {
  await show(line(1, "Hauptstraße 5"), line(2, "HAUPTSTRASSE 6"), line(3, "ﬁle"))
  const both = ["gate Hauptstraße 5", "gate HAUPTSTRASSE 6"]
  expect(await rowsWith("STRASSE")).toEqual(both)
  expect(await rowsWith("straße")).toEqual(both)
  expect(await rowsWith("aße 5")).toEqual(both.slice(0, 1))
  expect(await rowsWith("FILE")).toEqual(["gate ﬁle"])
})

describe("the text in the address", () => {
  test("is filled in again by the back button and by a second link", async () => {
    const { streams } = await openTailer("/tailer?text=orders")
    await say(streams[0], hello(), line(1, "orders"), line(2, "users"))
    await filterBy("users")
    await openPage("Checker")
    await goBack()
    expect(textFilter().value).toBe("orders")
    expect(rows()).toEqual(["gate orders"])

    await filterBy("")
    await followLink("/checker")
    await followLink("/tailer?text=orders")
    expect(textFilter().value).toBe("orders")
    expect(rows()).toEqual(["gate orders"])
  })

  test("doesn't come back while the page stays open", async () => {
    const { streams } = await openTailer("/tailer?text=orders")
    await say(streams[0], hello(), line(1, "orders"), line(2, "users"))
    await filterBy("users")
    streams[0].end()
    await advance(2000)
    await say(streams[1], hello({ run: "b" }), lineOf("b", 1, "more users"))
    expect(textFilter().value).toBe("users")
    expect(rows()).toEqual(["gate users", restarted, "gate more users"])
  })

  test("is taken as text with special characters", async () => {
    const { streams } = await openTailer("/tailer?text=a%2Bb+%26%20%5Bc")
    await say(streams[0], hello(), line(1, "A+B & [C]"), line(2, "a b"))
    expect(textFilter().value).toBe("a+b & [c")
    expect(rows()).toEqual(["gate A+B & [C]"])
  })
})

test("only a row about missing lines and no line yet isn't a missing match", async () => {
  await show(missing)
  await filterBy("orders")
  await switchChoice("gate", "checker")
  expect(readState().text).toContain("No lines yet")
  expect(readState().text).not.toContain("No lines match")
  expect(lineCount()).toBe("0 of 0 lines, keeps the latest 2,000")
})

test("a source that is hidden under one name isn't under another", async () => {
  const { streams } = await show(line(1, "one"))
  await switchChoice("gate")
  expect(rows()).toEqual([])
  streams[0].end()
  await advance(2000)
  await say(
    streams[1],
    hello({ run: "b", sources: ["gate2", "checker"] }),
    lineOf("b", 1, "two", { source: "gate2" })
  )
  expect(choices("Sources")).toEqual(["gate2now on", "checkerno lines on"])
  expect(rows()).toEqual(["gate one", restarted, "gate2 two"])
  expect(lineCount()).toBe("2 lines, keeps the latest 2,000")
})

test("the ages go on from the new hello, whatever the browser's clock says", async () => {
  const { streams } = await show(
    line(1, "one", { read_at: timeAt(-10_000), source: "checker" }),
    line(2, "two")
  )
  streams[0].end()
  await advance(0)
  vi.setSystemTime(Date.parse("2001-01-01T00:00:00Z"))
  await advance(1000)
  expect(choices("Sources")).toEqual([
    "gateat 14:02:07 on",
    "checkerat 14:01:57 on",
  ])
  await advance(1000)
  await say(streams[1], hello({ now: timeAt(120_000) }))
  expect(choices("Sources")).toEqual(["gate2m ago on", "checker2m ago on"])
  await advance(3000)
  await say(streams[1], line(3, "three", { read_at: timeAt(123_000) }))
  expect(choices("Sources")).toEqual(["gatenow on", "checker2m ago on"])
})

describe("the focus", () => {
  test("stays on a choice when a match arrives or a filter is taken off", async () => {
    const { streams } = await show(line(1, "one"))
    await filterBy("orders")
    act(() => choice("gate").focus())
    await say(streams[0], line(2, "orders"))
    expect(rows()).toEqual(["gate orders"])
    expect(document.activeElement).toBe(choice("gate"))

    await switchChoice("gate")
    expect(clearButton()).toBeTruthy()
    await switchChoice("gate")
    expect(rows()).toEqual(["gate orders"])
    expect(document.activeElement).toBe(choice("gate"))
  })

  test("moves to the text when a restart takes the button away", async () => {
    const { streams } = await show(line(1, "one"))
    await switchChoice("gate")
    act(() => clearButton().focus())
    streams[0].end()
    await advance(2000)
    await say(streams[1], hello({ run: "b", sources: ["checker"] }))
    expect(rows()).toEqual(["gate one", restarted])
    expect(document.activeElement).toBe(textFilter())
  })
})

describe("the place in the list", () => {
  const rowHeight = 22

  function layOut(element: HTMLElement) {
    let position = 0
    const isHidden = () =>
      element.closest("[hidden], [style*='display: none']") !== null
    const end = () => Math.max(0, element.scrollHeight - element.clientHeight)
    Object.defineProperties(element, {
      clientHeight: { get: () => (isHidden() ? 0 : 220) },
      scrollHeight: {
        get: () =>
          isHidden()
            ? 0
            : Math.max(220, element.querySelectorAll("li").length * rowHeight),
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
    return { element, end }
  }

  async function openList() {
    const page = await show(manyLines(1, 100))
    const layout = layOut(list()!)
    await say(page.streams[0], manyLines(101, 101))
    expect(layout.element.scrollTop).toBe(layout.end())
    expect(layout.end()).toBeGreaterThan(1000)
    return { ...page, ...layout }
  }

  test("is the newest line again after filters that hide all or most", async () => {
    const { streams, element, end } = await openList()
    await filterBy("refunds")
    expect(element.clientHeight).toBe(0)
    await say(streams[0], manyLines(102, 110))
    await filterBy("line 11")
    expect(rows()).toHaveLength(2)
    await filterBy("line 1")
    expect(rows()).toHaveLength(22)
    expect(element.scrollTop).toBe(end())
    await filterBy("")
    expect(element.scrollTop).toBe(end())
    await say(streams[0], manyLines(111, 120))
    expect(element.scrollTop).toBe(end())
  })

  test("stays while scrolled up and a filter leaves enough lines", async () => {
    const { streams, element, end } = await openList()
    element.scrollTop = 40
    element.dispatchEvent(new Event("scroll"))
    await filterBy("line 1")
    expect(rows()).toHaveLength(13)
    expect(end()).toBe(66)
    expect(element.scrollTop).toBe(40)
    await say(streams[0], manyLines(102, 110))
    expect(element.scrollTop).toBe(40)
    await filterBy("refunds")
    expect(element.clientHeight).toBe(0)
    await say(streams[0], manyLines(111, 115))
    await filterBy("")
    await say(streams[0], manyLines(116, 120))
    expect(element.scrollTop).toBe(40)
  })
})
