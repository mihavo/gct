import { screen } from "@testing-library/react"
import { describe, expect, test } from "vitest"
import { mixed } from "./checker-tables"
import { advance } from "./dashboard"
import { tableWith } from "./rounds-model"
import { strangeTables } from "./strange-tables"
import {
  hello,
  line,
  lineOf,
  missing,
  openTailer,
  restarted,
  rowElements,
  rows,
  say,
} from "./tailer"
import { openedLines, roundButtons, toggleRound } from "./tailer-rounds"

const checker = { source: "checker" }
const round = "round at 16:02:06"

function send(texts: string[], from = 1, source = "checker") {
  return texts.map((text, index) => line(from + index, text, { source })).join("")
}

async function show(...events: string[]) {
  const page = await openTailer()
  await say(page.streams[0], hello(), ...events)
  return page
}

const own = (texts: string[]) => texts.map((text) => `checker ${text}`)

describe("a table with", () => {
  test.each(Object.entries(strangeTables))(
    "%s is one row and opens to every line",
    async (name, { lines, result }) => {
      await show(send(lines))
      expect(rows()).toEqual([`checker ${round}, ${result}`])
      toggleRound()
      const [row] = rowElements()
      expect(openedLines(row)).toEqual(lines)
      if (name !== "names with tabs") {
        const notOk = Number(/^(\d+) of \d+ not ok$/.exec(result)?.[1] ?? 0)
        expect(row.querySelectorAll("div .font-bold")).toHaveLength(notOk)
      }
    }
  )

  test("1,100 targets is one row and opens to every line", async () => {
    const { lines, result } = tableWith(1100)
    await show(send(lines))
    expect(rows()).toEqual([`checker ${round}, ${result}`])
    toggleRound()
    expect(openedLines(rowElements()[0])).toEqual(lines)
  })

  test("an error cut at 16 KB has the rest of the line and says so", async () => {
    const start = mixed[4].slice(0, mixed[4].indexOf("Get"))
    const cut = start + "e".repeat(16 * 1024 - start.length)
    const texts = [...mixed.slice(0, 4), cut, ...mixed.slice(5)]
    await show(
      ...texts.map((text, index) =>
        line(index + 1, text, { ...checker, ...(index === 4 && { cut: true }) })
      )
    )
    expect(rows()).toEqual([`checker ${round}, 6 of 7 not ok`])
    toggleRound()
    const opened = openedLines(rowElements()[0])
    expect(opened).toEqual(texts.with(4, `${cut}Cut at 16 KB`))
    expect(screen.getAllByText("Cut at 16 KB")).toHaveLength(1)
  })
})

describe("a line of the same source", () => {
  const { lines, result } = strangeTables["names like a header"]

  test.each([
    ["", 1],
    ["", 3],
    ["no results", 2],
    ["no results", 4],
    [lines.at(-1)!, 1],
    [lines[3], 1],
    [`${lines.at(-1)} `, 3],
    [` ${lines.at(-1)}`, 3],
    [`${lines[0]} `, 3],
    ["round at 2026-12-29 16:02:06.5", 3],
    ["TARGET  STATUS  EXPECTED  RESULT  DURATION", 1],
    ["a       200     200       OK      1ms       ", 3],
    [lines[3].slice(1), 3],
    [lines[3].trimEnd().slice(0, 60), 3],
    ["\t".repeat(120), 3],
    ["2026/12/29 16:02:06 ERROR rendering results error=EOF", 3],
  ])("%j before line %i has its own row", async (text, at) => {
    await show(send(lines.toSpliced(at, 0, text)))
    expect(rows()).toEqual([`checker ${round}, ${result}`, `checker ${text}`])
    toggleRound()
    expect(openedLines(rowElements()[0])).toEqual(lines)
  })

  test("that misses one column by a character has its own row", async () => {
    const starts = [...lines[1].matchAll(/ {2}(?=\S)/g)].map(({ index }) => index)
    expect(starts).toHaveLength(5)
    const near = starts.flatMap((at) => [
      lines[2].slice(0, at) + "x" + lines[2].slice(at + 1),
      lines[2].slice(0, at + 1) + "x" + lines[2].slice(at + 2),
    ])
    await show(send(lines.toSpliced(3, 0, ...near)))
    expect(rows()).toEqual([`checker ${round}, ${result}`, ...own(near)])
  })

  test("after the end is never part of the round", async () => {
    await show(send([...lines, ...lines.slice(1), "no results"]))
    expect(rows()).toEqual([
      `checker ${round}, ${result}`,
      ...own([...lines.slice(1), "no results"]),
    ])
  })

  test("after an empty round is never part of it", async () => {
    await show(send([lines[0], "no results", ...lines.slice(1)]))
    expect(rows()).toEqual([
      `checker ${round}, no results`,
      ...own(lines.slice(1)),
    ])
  })
})

test("a line of a table from another source doesn't join a round", async () => {
  const { lines } = tableWith(2)
  await show(send(lines.slice(0, 3)), send(lines.slice(1), 4, "gate"))
  expect(rows()).toEqual([
    `checker ${round}`,
    ...lines.slice(1).map((text) => `gate ${text}`),
  ])
})

describe("two open rounds both end", () => {
  const { lines } = tableWith(2)
  const starts = send(lines.slice(0, 3)) + send(lines.slice(0, 3), 4, "second")
  const both = [`checker ${round}`, `second ${round}`]
  const rest = (from: number) =>
    send(lines.slice(3), from) + send(lines.slice(3), from + 2, "second")
  const restRows = ["checker", "second"].flatMap((source) =>
    lines.slice(3).map((text) => `${source} ${text}`)
  )

  test("with a gap", async () => {
    await show(starts, missing, rest(127))
    expect(rows()).toEqual([...both, "120 lines are missing", ...restRows])
  })

  test("with a gap found after a reconnect", async () => {
    const { streams } = await show(starts)
    streams[0].end()
    await advance(2000)
    await say(streams[1], hello(), missing, rest(127))
    expect(rows()).toEqual([...both, "120 lines are missing", ...restRows])
  })

  test("with a restart, and new ones begin after it", async () => {
    const { streams } = await show(starts)
    streams[0].end()
    await advance(2000)
    const after = lines.map((text, index) =>
      lineOf("b", index + 1, text, checker)
    )
    await say(streams[1], hello({ run: "b" }), ...after)
    expect(rows()).toEqual([
      ...both,
      restarted,
      `checker ${round}, all 2 ok`,
    ])
  })
})

describe("when the page is full", () => {
  const { lines } = tableWith(2)
  const big = tableWith(1500).lines

  test("a pushed out round doesn't end the next one of its source", async () => {
    const { streams } = await show(send(lines.slice(0, 3)))
    await say(streams[0], send(big, 4, "second"))
    await say(streams[0], send(big.slice(0, 494), 1507, "third"))
    expect(rows()).toHaveLength(3)
    await say(streams[0], send([lines[3], ...lines], 2001))
    expect(rows()).toEqual([
      `third ${round}`,
      `checker ${lines[3]}`,
      `checker ${round}, all 2 ok`,
    ])
  })

  test("a gap leaves with the round below it", async () => {
    const { streams } = await show(line(1, "first"), missing)
    await say(streams[0], send(lines, 122), missing, send(big, 247, "second"))
    await say(streams[0], send(big.slice(0, 491), 1750))
    expect(rows()).toHaveLength(6)
    await say(streams[0], line(2241, "a"))
    expect(rows().slice(0, 2)).toEqual([
      "120 lines are missing",
      `checker ${round}, all 2 ok`,
    ])
    await say(streams[0], line(2242, "b"))
    expect(rows()).toEqual([
      "120 lines are missing",
      `second ${round}, all 1500 ok`,
      `checker ${round}`,
      "gate a",
      "gate b",
    ])
  })

  test("a round further down keeps growing", async () => {
    const { streams } = await show(send(big, 1, "second"))
    await say(streams[0], send(big.slice(0, 497), 1504))
    expect(rows()).toHaveLength(2)
    await say(streams[0], send(big.slice(497), 2001))
    expect(rows()).toEqual([`checker ${round}, all 1500 ok`])
    toggleRound()
    expect(openedLines(rowElements()[0])).toEqual(big)
    expect(roundButtons()).toHaveLength(1)
  })
})
