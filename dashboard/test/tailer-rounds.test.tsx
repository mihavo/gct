import { act, fireEvent, screen } from "@testing-library/react"
import { describe, expect, test } from "vitest"
import { allOk, mixed, none, odd, one } from "./checker-tables"
import { advance } from "./dashboard"
import {
  hello,
  line,
  lineOf,
  manyLines,
  missing,
  openTailer,
  readState,
  restarted,
  rowElements,
  rows,
  say,
  timeAt,
} from "./tailer"

const checker = { source: "checker" }
const mixedRow = "checker round at 16:02:06, 6 of 7 not ok"
const unfinishedRow = "checker round at 16:02:06"
const logLine = "2026/12/29 16:02:06 INFO Shutting down worker..."

function table(from: number, texts: string[], changes: object = checker) {
  return texts.map((text, index) => line(from + index, text, changes))
}

function toggle(index = 0) {
  const button = screen.getAllByRole("button", { name: /round at/ })[index]
  act(() => button.click())
  return button
}

function openedLines(row: Element) {
  return [...row.querySelectorAll(":scope > div")].map(
    ({ textContent }) => textContent
  )
}

async function show(...events: string[]) {
  const page = await openTailer()
  await say(page.streams[0], hello() + events.join(""))
  return page
}

describe("a round", () => {
  test.each([
    ["with targets that aren't ok", mixed, "6 of 7 not ok"],
    ["where all are ok", allOk, "all 2 ok"],
    ["with a single target", one, "1 of 1 ok"],
    ["without results", none, "no results"],
    ["with unusual names", odd, "3 of 7 not ok"],
  ])("%s is one row and opens to every line", async (_, texts, result) => {
    await show(...table(1, texts), line(50, "next"))
    expect(rows()).toEqual([
      `checker round at 16:02:06, ${result}`,
      "gate next",
    ])
    const button = toggle()
    expect(button.getAttribute("aria-expanded")).toBe("true")
    expect(openedLines(rowElements()[0])).toEqual(texts)
    toggle()
    expect(button.getAttribute("aria-expanded")).toBe("false")
    expect(openedLines(rowElements()[0])).toEqual([])
  })

  test("shows markup in a name and in an error only as text", async () => {
    await show(...table(1, odd))
    toggle()
    expect(rowElements()[0].querySelector("i, b")).toBeNull()
  })

  test("marks each result that isn't OK, also after a wide name", async () => {
    await show(...table(1, odd))
    toggle()
    const bold = [...rowElements()[0].querySelectorAll(".font-bold")]
    expect(bold.map(({ textContent }) => textContent)).toEqual([
      "Outcome(9)",
      "200",
      "FAIL",
      "TIMEOUT",
    ])
  })

  test("says that a line in it was cut", async () => {
    const cut = lineOf("0198f3c2", 5, mixed[4], { ...checker, cut: true })
    await show(...table(1, mixed.slice(0, 4)), cut, ...table(6, mixed.slice(5)))
    toggle()
    expect(openedLines(rowElements()[0])[4]).toBe(`${mixed[4]}Cut at 16 KB`)
  })

  test("stays in its place and open while it grows", async () => {
    const { streams } = await show(line(1, "before"))
    let number = 2
    for (const [index, text] of mixed.entries()) {
      await say(streams[0], line(number++, text, checker))
      await say(streams[0], line(number++, `between ${index}`))
      if (index === 0) {
        toggle()
      }
      expect(rowElements()).toHaveLength(index + 3)
      expect(openedLines(rowElements()[1])).toEqual(mixed.slice(0, index + 1))
      const button = screen.getByRole("button", { name: /round at/ })
      expect(button.textContent).toBe(
        index === mixed.length - 1 ? mixedRow : unfinishedRow
      )
    }
  })

  test.each([1, 2, 5])(
    "isn't ended by a log line after %i of its lines",
    async (at) => {
      const texts = [...mixed.slice(0, at), logLine, ...mixed.slice(at)]
      await show(...table(1, texts))
      expect(rows()).toEqual([mixedRow, `checker ${logLine}`])
    }
  )

  test("ends when the next one of its source begins", async () => {
    await show(...table(1, mixed.slice(0, 4)), ...table(10, allOk))
    expect(rows()).toEqual([unfinishedRow, "checker round at 16:02:06, all 2 ok"])
  })

  test("doesn't mix with the round of another source", async () => {
    const both = mixed.flatMap((text, index) => [
      line(2 * index + 1, text, checker),
      line(2 * index + 2, text, { source: "second" }),
    ])
    await show(...both)
    expect(rows()).toEqual([mixedRow, mixedRow.replace("checker", "second")])
    toggle(1)
    expect(openedLines(rowElements()[1])).toEqual(mixed)
  })
})

describe("no round begins", () => {
  test("in the middle of a table", async () => {
    await show(...table(1, mixed.slice(1)))
    expect(rows()).toEqual(mixed.slice(1).map((text) => `checker ${text}`))
  })

  test.each([
    `${mixed[0]} `,
    ` ${mixed[0]}`,
    `the ${mixed[0]}`,
    "round at noon",
    `\u001b[2m${mixed[0]}\u001b[0m`,
  ])("with %j", async (text) => {
    await show(line(1, text), line(2, "no results"))
    expect(rows()).toEqual([`gate ${text}`, "gate no results"])
  })
})

describe("an open round", () => {
  const rest = mixed.slice(3)
  const restRows = rest.map((text) => `checker ${text}`)

  test("ends with a gap", async () => {
    await show(...table(1, mixed.slice(0, 3)), missing, ...table(124, rest))
    expect(rows()).toEqual([unfinishedRow, "120 lines are missing", ...restRows])
  })

  test("ends with a restart of the tailer", async () => {
    const { streams } = await show(...table(1, mixed.slice(0, 3)))
    streams[0].end()
    await advance(2000)
    const after = rest.map((text, index) => lineOf("b", index + 1, text, checker))
    await say(streams[1], hello({ run: "b" }), ...after)
    expect(rows()).toEqual([unfinishedRow, restarted, ...restRows])
  })

  test("goes on after an interruption that lost nothing", async () => {
    const { streams } = await show(...table(1, mixed.slice(0, 3)))
    streams[0].end()
    await advance(2000)
    await say(streams[1], hello(), ...table(4, rest))
    expect(rows()).toEqual([mixedRow])
  })
})

describe("the 2,000 lines", () => {
  function countLines() {
    screen
      .queryAllByRole("button", { name: /round at/, expanded: false })
      .forEach((button) => fireEvent.click(button))
    return rowElements().reduce(
      (count, row) => count + (openedLines(row).length || 1),
      0
    )
  }

  test("include the lines in rounds, which leave as a whole", async () => {
    const { streams } = await show(...table(1, mixed), manyLines(11, 2000))
    expect(rows()).toHaveLength(1991)
    expect(countLines()).toBe(2000)
    await say(streams[0], manyLines(2001, 2001))
    expect(rows()[0]).toBe("gate line 11")
    expect(rows()).toHaveLength(1991)
  })

  test.each(["at once", "line by line"])(
    "push out an open round, and its rest are normal rows, %s",
    async (how) => {
      const { streams } = await show(...table(1, mixed.slice(0, 3)))
      const events = [manyLines(4, 2000), ...table(2001, mixed.slice(3))]
      for (const event of how === "at once" ? [events.join("")] : events) {
        await say(streams[0], event)
      }
      expect(rows()).toHaveLength(2000)
      expect(rows()[0]).toBe("gate line 8")
      expect(rows().slice(-7)).toEqual(
        mixed.slice(3).map((text) => `checker ${text}`)
      )
    }
  )

  test("are never exceeded by a single round", async () => {
    const big = [
      ...mixed.slice(0, 2),
      ...Array.from({ length: 1999 }, () => mixed[2]),
      "1999 targets, 1999 ok, 0 not ok",
    ]
    const { streams } = await show(...table(1, big.slice(0, 2000)))
    expect(rows()).toEqual([unfinishedRow])
    expect(countLines()).toBe(2000)
    await say(streams[0], ...table(2001, big.slice(2000)))
    expect(rows()).toEqual(big.slice(2000).map((text) => `checker ${text}`))
  })
})

test("the header tells the age of a line in a round further up", async () => {
  await show(
    line(1, mixed[0], checker),
    line(2, "gate", { read_at: timeAt(-60_000) }),
    line(3, mixed[1], { ...checker, read_at: timeAt(-5000) })
  )
  expect(readState().header).toContain("Last line 5s ago")
})
