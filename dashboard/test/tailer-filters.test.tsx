import { act, screen } from "@testing-library/react"
import { beforeEach, describe, expect, test, vi } from "vitest"
import { allOk, mixed, none } from "./checker-tables"
import { advance, followLink, openPage } from "./dashboard"
import { setTimeZone } from "./reading"
import {
  alive,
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
import {
  choice,
  choices,
  filterBy,
  lineCount,
  rowsWith,
  switchChoice,
  textFilter,
} from "./tailer-filters"
import { openedLines, roundButtons, toggleRound } from "./tailer-rounds"

const time = "2026/12/29 14:02:07"
const round = "checker round at 16:02:06"

beforeEach(() => setTimeZone("UTC"))

function table(from: number, texts = mixed) {
  return texts
    .map((text, index) => line(from + index, text, { source: "checker" }))
    .join("")
}

async function show(...events: string[]) {
  const page = await openTailer()
  await say(page.streams[0], hello(), ...events)
  return page
}

describe("the text filter", () => {
  test("takes the text as it is, in any case and without outer spaces", async () => {
    await show(line(1, "a [b] c.d *"), line(2, "a b cxd"), line(3, "ORDERS 5µs"))
    expect(await rowsWith("[b]")).toEqual(["gate a [b] c.d *"])
    expect(await rowsWith("c.d")).toEqual(["gate a [b] c.d *"])
    expect(await rowsWith("*")).toEqual(["gate a [b] c.d *"])
    expect(await rowsWith("  Orders ")).toEqual(["gate ORDERS 5µs"])
    expect(await rowsWith("5Μs")).toEqual(["gate ORDERS 5µs"])
    expect(await rowsWith("   ")).toHaveLength(3)
    expect(lineCount()).toBe("3 lines, keeps the latest 2,000")
  })

  test.each([
    ["STRAẞE", "straße"],
    ["STRAẞE", "strasse"],
    ["straße", "STRAẞE"],
    ["\u212a", "k"],
    ["\u2126", "ω"],
    ["ΟΔΟΣ", "οδοσ"],
    ["İSTANBUL", "i\u0307stanbul"],
  ])("finds %s by %s", async (written, typed) => {
    await show(line(1, `a ${written} b`), line(2, "other"))
    expect(await rowsWith(typed)).toEqual([`gate a ${written} b`])
  })

  test("searches the whole text, also where the page moves a part", async () => {
    const text = `${time} INFO Request Details RequestID=7 path=/orders`
    await show(line(1, text), line(2, "other"))
    for (const part of ["12/29 14:02", "info req", "details requestid=7 path"]) {
      expect(await rowsWith(part)).toHaveLength(1)
    }
    expect(await rowsWith("gate")).toEqual([])
  })

  test("comes from the address and isn't written there", async () => {
    const { streams } = await openTailer("/tailer?text=orders")
    await say(streams[0], hello(), line(1, "orders"), line(2, "users"))
    expect(textFilter().value).toBe("orders")
    expect(rows()).toEqual(["gate orders"])

    expect(await rowsWith("users")).toEqual(["gate users"])
    expect(window.location.search).toBe("?text=orders")
  })

  test("from an address wins over the remembered one, alone", async () => {
    await show(line(1, "orders"), line(2, "users"))
    await filterBy("users")
    await switchChoice("checker", "WARN")
    await openPage("Checker")
    await openPage("Tailer")
    expect(textFilter().value).toBe("users")

    await followLink("/checker")
    await followLink("/tailer?text=")
    expect(textFilter().value).toBe("users")

    await followLink("/checker")
    await followLink("/tailer?text=%20")
    expect(textFilter().value).toBe("users")

    await followLink("/checker")
    await followLink("/tailer?text=orders")
    expect(textFilter().value).toBe("orders")
    expect(rows()).toEqual(["gate orders"])
    expect(choice("checker").getAttribute("aria-pressed")).toBe("false")
    expect(choice("WARN").getAttribute("aria-pressed")).toBe("false")
  })
})

describe("a round under a text filter", () => {
  test("shows the target that matches, or how many do", async () => {
    await show(table(1))
    expect(await rowsWith("orders")).toEqual([`${round}, orders UNREACHABLE`])
    expect(lineCount()).toBe("1 of 10 lines, keeps the latest 2,000")
    toggleRound()
    expect(openedLines(rowElements()[0])).toEqual([mixed[4]])

    await filterBy(`get "`)
    expect(roundButtons()[0].textContent).toBe(`${round}, 2 targets match`)
    expect(openedLines(rowElements()[0])).toEqual([mixed[4], mixed[6]])

    await filterBy("")
    expect(roundButtons()[0].textContent).toBe(`${round}, 6 of 7 not ok`)
    expect(openedLines(rowElements()[0])).toEqual(mixed)
  })

  test("shows the whole round when another of its lines matches", async () => {
    await show(table(1), table(20, none))
    const all = [`${round}, 6 of 7 not ok`, `${round}, no results`]
    expect(await rowsWith("16:02:06")).toEqual(all)
    expect(await rowsWith("7 targets")).toEqual(all.slice(0, 1))
    expect(await rowsWith("no results")).toEqual(all.slice(1))
    expect(await rowsWith("refunds")).toEqual([])
  })

  test("doesn't search the line with the column names", async () => {
    const { streams } = await show(table(1, allOk), table(10, none))
    for (const name of ["error", "expected", "status", "duration  error"]) {
      expect(await rowsWith(name)).toEqual([])
    }
    expect(await rowsWith("0 not ok")).toEqual([`${round}, all 2 ok`])

    await say(streams[0], table(20, mixed.slice(0, 2)))
    expect(await rowsWith("error")).toEqual([])
    expect(await rowsWith("16:02:06")).toHaveLength(3)
    await filterBy("error")
    await say(streams[0], table(22, mixed.slice(2)))
    expect(rows()).toEqual([`${round}, zebra ERROR`])
  })

  test("changes while the round grows", async () => {
    const { streams } = await show(table(1, mixed.slice(0, 4)))
    expect(await rowsWith(`get "`)).toEqual([])
    await say(streams[0], table(5, mixed.slice(4, 6)))
    expect(rows()).toEqual([`${round}, orders UNREACHABLE`])
    await say(streams[0], table(7, mixed.slice(6)))
    expect(rows()).toEqual([`${round}, 2 targets match`])
  })

  test("finds the last target of a round that a gap has ended", async () => {
    await show(table(1, mixed.slice(0, 5)), missing)
    expect(await rowsWith("orders")).toEqual([
      `${round}, orders UNREACHABLE`,
      "120 lines are missing",
    ])
  })

  test("stays open while a filter hides it", async () => {
    await show(table(1), line(20, "gate"))
    toggleRound()
    await switchChoice("checker")
    expect(roundButtons()).toEqual([])
    await switchChoice("checker")
    expect(openedLines(rowElements()[0])).toEqual(mixed)
  })
})

describe("the level filter", () => {
  test("takes rounds and unknown levels as lines without a level", async () => {
    await show(
      line(1, `${time} INFO one`),
      line(2, `${time} WARN two`),
      line(3, `${time} ERROR three`),
      line(4, `${time} DEBUG four`),
      table(5)
    )
    await switchChoice("INFO", "WARN", "ERROR")
    expect(choices("Levels")).toEqual([
      "INFO off",
      "WARN off",
      "ERROR off",
      "No level on",
    ])
    expect(rows()).toEqual([
      `gate ${time} DEBUG four`,
      `${round}, 6 of 7 not ok`,
    ])
    await switchChoice("No level", "WARN")
    expect(rows()).toEqual([`gate ${time} WARN two`])
  })
})

describe("the sources", () => {
  test("show the age of their last line by the tailer's clock", async () => {
    const { streams } = await show(
      line(1, "one", { read_at: timeAt(-60_000), source: "checker" })
    )
    expect(choices("Sources")).toEqual(["gateno lines on", "checker1m ago on"])
    vi.setSystemTime(Date.parse("2030-01-01T00:00:00Z"))
    await say(streams[0], manyLines(2, 2001))
    await advance(3000)
    expect(rows()).toHaveLength(2000)
    expect(choices("Sources")).toEqual(["gate3s ago on", "checker1m ago on"])
    await say(streams[0], alive(60_000))
    expect(choices("Sources")).toEqual(["gate1m ago on", "checker2m ago on"])

    streams[0].end()
    await advance(0)
    expect(choices("Sources")).toEqual([
      "gateat 14:02:07 on",
      "checkerat 14:01:07 on",
    ])
  })

  test("are the new ones after a restart, and old lines stay", async () => {
    const { streams } = await show(
      line(1, "one"),
      line(2, "two", { source: "checker" })
    )
    await switchChoice("gate")
    expect(rows()).toEqual(["checker two"])
    streams[0].end()
    await advance(2000)
    await say(
      streams[1],
      hello({ run: "b", sources: ["checker", "issuer"] }),
      lineOf("b", 1, "three", { source: "issuer" })
    )
    expect(choices("Sources")).toEqual(["checkernow on", "issuernow on"])
    expect(rows()).toEqual(["gate one", "checker two", restarted, "issuer three"])
  })
})

describe("without a match", () => {
  test("the page says so, and clearing the filters brings all back", async () => {
    await show(line(1, "one"), line(2, "two"))
    await filterBy(" refunds ")
    expect(rows()).toEqual([])
    expect(readState().text).toContain('No lines match "refunds"')
    expect(readState().text).toContain("only the 2 lines on this page")
    expect(readState().text).not.toContain("No lines yet")

    await switchChoice("gate", "INFO")
    expect(readState().text).toContain("No lines match these filters")
    const clear = screen.getByRole("button", { name: "Clear filters" })
    act(() => clear.click())
    await advance(0)
    expect(rows()).toEqual(["gate one", "gate two"])
    expect(document.activeElement).toBe(textFilter())
    expect(textFilter().value).toBe("")
  })

  test("a line that arrives moves the focus from the button", async () => {
    const { streams } = await show(line(1, "one"))
    await filterBy("orders")
    const clear = screen.getByRole("button", { name: "Clear filters" })
    act(() => clear.focus())
    await say(streams[0], line(2, "orders"))
    expect(rows()).toEqual(["gate orders"])
    expect(document.activeElement).toBe(textFilter())
  })

  test.each([
    ["source", ["gate", "checker"]],
    ["level", ["INFO", "WARN", "ERROR", "No level"]],
  ])("every %s being off differs from no lines yet", async (_, names) => {
    const { streams } = await show()
    await switchChoice(...names)
    expect(readState().text).toContain("No lines yet")
    expect(readState().text).not.toContain("No lines match")
    await say(streams[0], line(1, "one"))
    expect(readState().text).toContain("No lines match these filters")
    expect(readState().text).not.toContain("No lines yet")
  })

  test("the rows about missing lines stay", async () => {
    await show(line(1, "one"), missing, line(200, "two"))
    await filterBy("refunds")
    expect(rows()).toEqual(["120 lines are missing"])
    expect(readState().text).toContain('No lines match "refunds"')
    await filterBy("")
    await switchChoice("gate", "checker")
    expect(rows()).toEqual(["120 lines are missing"])
  })
})

test("lines come and go while they are hidden", async () => {
  const { streams } = await show(manyLines(1, 1999), line(2000, "orders"))
  expect(await rowsWith("orders")).toEqual(["gate orders"])
  await say(streams[0], manyLines(2001, 2100), line(2101, "more orders"))
  expect(rows()).toEqual(["gate orders", "gate more orders"])
  expect(lineCount()).toBe("2 of 2,000 lines, keeps the latest 2,000")

  await filterBy("")
  const expected = Array.from({ length: 2000 }, (_, index) => {
    const number = index + 102
    return number === 2000
      ? "gate orders"
      : number === 2101
        ? "gate more orders"
        : `gate line ${number}`
  })
  expect(rows()).toEqual(expected)
})
