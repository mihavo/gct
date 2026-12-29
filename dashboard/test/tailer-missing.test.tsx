import { beforeEach, describe, expect, test } from "vitest"
import { advance, hideTab, openPage, showTab } from "./dashboard"
import { linesOf, openWithTailer } from "./fake-tailer"
import { setTimeZone } from "./reading"
import {
  alive,
  askedAfter,
  expectLive,
  expectLoading,
  expectLost,
  failure,
  hello,
  line,
  lineOf,
  list,
  manyLines,
  missing,
  missingLines,
  openTailer,
  readState,
  restarted,
  rows,
  run,
  say,
} from "./tailer"

const nextRun = "0198f3c3"

beforeEach(() => setTimeZone("UTC"))

const leaving = {
  "a hidden tab": [hideTab, showTab],
  "another page": [() => openPage("Checker"), () => openPage("Tailer")],
} as const

const ways = Object.keys(leaving) as (keyof typeof leaving)[]

async function reconnect() {
  await advance(2100)
}

describe("after an interruption the page shows every line once", () => {
  test.each(["end", "breakOff", "inside"] as const)(
    "wherever the connection stops: %s",
    async (how) => {
      const { tailer } = await openWithTailer({ lines: 2 })
      const { run } = tailer
      expect(rows()).toEqual(linesOf(run(), 1, 2))

      for (let afterEvents = 0; afterEvents <= 4; afterEvents++) {
        tailer.endStreams()
        tailer.write(3)
        tailer.breakLater(afterEvents, how)
        await reconnect()
        tailer.write(1)
        await reconnect()
        await reconnect()
        expect(tailer.breaksLater()).toBe(false)
        expect(rows()).toEqual(linesOf(run(), 1, tailer.newest()))
        expectLive()
      }
      expect(tailer.openStreams()).toHaveLength(1)
    }
  )

  test("when the tailer is stopped, frozen and left for a while", async () => {
    const { tailer } = await openWithTailer({ lines: 5 })
    tailer.freeze()
    tailer.write(3)
    await advance(5000)
    expectLost()
    expect(rows()).toEqual(linesOf(tailer.run(), 1, 5))
    await advance(10_000)
    tailer.goOn()
    await reconnect()
    expect(rows()).toEqual(linesOf(tailer.run(), 1, 8))

    for (const way of ways) {
      const [leave, comeBack] = leaving[way]
      await leave()
      tailer.write(4)
      await advance(60_000)
      await comeBack()
      await advance(100)
    }
    expect(rows()).toEqual(linesOf(tailer.run(), 1, 16))
    expectLive()
    expect(tailer.openStreams()).toHaveLength(1)
  })
})

describe("the page asks for what comes after the last line it received", () => {
  test.each(ways)("also when it wasn't drawn: %s", async (way) => {
    const [leave, comeBack] = leaving[way]
    const { streams } = await openTailer("/")
    await openPage("Tailer")
    await say(streams[0], hello(), line(1, "one"))
    expect(askedAfter(streams[0])).toBeNull()
    streams[0].send(line(2, "two"))
    await advance(10)
    await leave()
    await comeBack()
    await advance(0)

    expect(rows()).toEqual(["gate one", "gate two"])
    expect(askedAfter(streams[1])).toBe(`${run}-2`)
  })

  test("also when the connection ends or something invalid follows", async () => {
    const { streams } = await openTailer()
    streams[0].send(hello() + line(1, "one"))
    await advance(0)
    streams[0].breakOff()
    await advance(2000)
    expect(rows()).toEqual(["gate one"])
    expect(askedAfter(streams[1])).toBe(`${run}-1`)

    await say(streams[1], hello() + line(2, "two") + missingLines(0))
    expectLost()
    expect(rows()).toEqual(["gate one", "gate two"])
    await advance(2000)
    expect(askedAfter(streams[2])).toBe(`${run}-2`)
  })

  test("and not after a line that came only in part", async () => {
    const { streams } = await openTailer()
    await say(streams[0], hello(), line(1, "one"), line(2, "two").slice(0, -1))
    streams[0].end()
    await advance(2000)
    expect(askedAfter(streams[1])).toBe(`${run}-1`)
  })

  test("on every attempt, however many fail", async () => {
    const { tailer, answers } = await openWithTailer({ lines: 3 })
    tailer.stop()
    await advance(8000)
    answers.tailer = failure
    await advance(8000)
    answers.tailer = tailer.program
    await advance(4000)

    expect(tailer.askedAfter.length).toBeGreaterThanOrEqual(5)
    expect(tailer.askedAfter[0]).toBeNull()
    expect(new Set(tailer.askedAfter.slice(1))).toEqual(
      new Set([`${tailer.run()}-3`])
    )
    expect(rows()).toEqual(linesOf(tailer.run(), 1, 3))
  })

  test("and for everything before its first line", async () => {
    const { tailer } = await openWithTailer()
    expect(readState().text).toContain("No lines yet")
    tailer.endStreams()
    await reconnect()
    await hideTab()
    tailer.write(2)
    await showTab()
    await advance(100)

    expect(tailer.askedAfter).toEqual([null, null, null])
    expect(rows()).toEqual(linesOf(tailer.run(), 1, 2))
  })

  test("with every character of the id", async () => {
    const strange = "a+b c&after=x#%41/é-1"
    const { streams } = await openTailer()
    await say(
      streams[0],
      hello({ run: strange }),
      lineOf(strange, 7, "strange")
    )
    streams[0].end()
    await advance(2000)

    const { searchParams } = new URL(streams[1].request.url)
    expect([...searchParams]).toEqual([["after", `${strange}-7`]])
  })
})

describe("the row about missing lines", () => {
  test.each([
    [1, "1 line is missing"],
    [2, "2 lines are missing"],
    [120, "120 lines are missing"],
    [999, "999 lines are missing"],
    [1000, "1,000 lines are missing"],
    [1_234_567, "1,234,567 lines are missing"],
  ])("says how many: %i", async (count, text) => {
    const { streams } = await openTailer()
    await say(
      streams[0],
      hello(),
      line(1, "one"),
      missingLines(count),
      line(count + 2, "two")
    )
    expect(rows()).toEqual(["gate one", text, "gate two"])
  })

  test("counts what a page missed while it was away", async () => {
    const { tailer } = await openWithTailer({ lines: 10 })
    await hideTab()
    tailer.write(2003)
    await showTab()
    await advance(100)

    expect(rows()).toEqual([
      "3 lines are missing",
      ...linesOf(tailer.run(), 14, 2013),
    ])
    tailer.write(1)
    await advance(100)
    expect(rows()).toEqual(linesOf(tailer.run(), 15, 2014))
  })

  test("isn't there when nothing is missing", async () => {
    const { tailer } = await openWithTailer({ lines: 10 })
    await hideTab()
    tailer.write(2000)
    await showTab()
    await advance(100)
    expect(rows()).toEqual(linesOf(tailer.run(), 11, 2010))
  })

  test("appears while a page is too slow, each time", async () => {
    const { tailer } = await openWithTailer({ kept: 5, lines: 2 })
    tailer.writeTooFast(8)
    await advance(100)
    tailer.writeTooFast(6)
    await advance(100)

    const { run, openStreams, askedAfter } = tailer
    expect(rows()).toEqual([
      ...linesOf(run(), 1, 2),
      "3 lines are missing",
      ...linesOf(run(), 6, 10),
      "1 line is missing",
      ...linesOf(run(), 12, 16),
    ])
    expect(openStreams()).toHaveLength(1)
    expect(askedAfter).toHaveLength(1)
  })

  test.each(["end", "breakOff", "inside"] as const)(
    "has the newest number when the connection breaks behind it: %s",
    async (how) => {
      const { tailer } = await openWithTailer({ kept: 5, lines: 2 })
      const before = tailer.run()
      tailer.endStreams()
      for (let time = 0; time < 3; time++) {
        tailer.write(10)
        tailer.breakLater(2, how)
        await reconnect()
      }
      await advance(2000)

      expect(new Set(tailer.askedAfter.slice(1))).toEqual(
        new Set([`${before}-2`])
      )
      expect(rows()).toEqual([
        ...linesOf(before, 1, 2),
        "25 lines are missing",
        ...linesOf(before, 28, 32),
      ])
    }
  )

  test("is replaced on the page while no line has followed", async () => {
    const { streams } = await openTailer()
    await say(streams[0], hello(), line(1, "one"), missing)
    expect(rows()).toEqual(["gate one", "120 lines are missing"])
    streams[0].end()
    await advance(2000)
    expect(askedAfter(streams[1])).toBe(`${run}-1`)
    await say(streams[1], hello())
    expect(rows()).toEqual(["gate one", "120 lines are missing"])
    await say(streams[1], missingLines(150), line(152, "two"))
    expect(rows()).toEqual(["gate one", "150 lines are missing", "gate two"])
  })

  test("before the first line goes when the page asks for everything", async () => {
    const { tailer } = await openWithTailer({ kept: 5 })
    tailer.breakLater(1, "end")
    tailer.writeTooFast(8)
    await advance(100)
    expect(rows()).toEqual([])
    await reconnect()

    expect(tailer.askedAfter).toEqual([null, null])
    expect(rows()).toEqual(linesOf(tailer.run(), 4, 8))
  })

  test("before the first line is shown above it", async () => {
    const { tailer } = await openWithTailer({ kept: 5 })
    tailer.writeTooFast(8)
    await advance(100)
    expect(rows()).toEqual([
      "3 lines are missing",
      ...linesOf(tailer.run(), 4, 8),
    ])
  })

  test.each([0, -1, 1.5, "120", null, true, [3], undefined])(
    "isn't made from %j, which loses the connection",
    async (count) => {
      const { streams, openStreams } = await openTailer()
      await say(
        streams[0],
        hello(),
        line(1, "one"),
        missingLines(count) + line(2, "two")
      )
      expectLost()
      expect(rows()).toEqual(["gate one"])
      expect(openStreams()).toEqual([])
    }
  )

  test("can't come before hello", async () => {
    const { streams } = await openTailer()
    await say(streams[0], missing + hello() + line(1, "one"))
    expectLost()
    expect(rows()).toEqual([])
  })
})

describe("the row about a restart", () => {
  test("stands between the lines of two runs, once for each", async () => {
    const { tailer } = await openWithTailer({ lines: 3 })
    const runs = [tailer.run()]
    for (let time = 0; time < 3; time++) {
      tailer.restart()
      runs.push(tailer.run())
      tailer.write(3)
      await reconnect()
    }
    expect(rows()).toEqual([
      ...linesOf(runs[0], 1, 3),
      restarted,
      ...linesOf(runs[1], 1, 3),
      restarted,
      ...linesOf(runs[2], 1, 3),
      restarted,
      ...linesOf(runs[3], 1, 3),
    ])
    expectLive()
  })

  test("is one row for several restarts without a line", async () => {
    const { tailer } = await openWithTailer({ lines: 3 })
    const first = tailer.run()
    for (let time = 0; time < 4; time++) {
      tailer.restart()
      await reconnect()
      expect(rows()).toEqual([...linesOf(first, 1, 3), restarted])
    }
    tailer.endStreams()
    await reconnect()
    expect(new Set(tailer.askedAfter.slice(1))).toEqual(new Set([`${first}-3`]))

    tailer.write(1)
    await advance(100)
    expect(rows()).toEqual([
      ...linesOf(first, 1, 3),
      restarted,
      ...linesOf(tailer.run(), 1, 1),
    ])
  })

  test("comes only with the new run's hello", async () => {
    const { tailer } = await openWithTailer({ lines: 3 })
    const first = linesOf(tailer.run(), 1, 3)
    tailer.stop()
    await advance(10_000)
    expectLost()
    expect(rows()).toEqual(first)
    tailer.start()
    await reconnect()
    expectLive()
    expect(rows()).toEqual([...first, restarted])
  })

  test("doesn't stand above more than 2,000 new lines", async () => {
    const { tailer } = await openWithTailer({ lines: 1500 })
    tailer.restart()
    tailer.write(2500)
    await reconnect()
    expect(rows()).toEqual([restarted, ...linesOf(tailer.run(), 501, 2500)])
    tailer.write(1)
    await advance(100)
    expect(rows()).toEqual(linesOf(tailer.run(), 502, 2501))
  })

  test("stands in front of lines that the new run is missing", async () => {
    const { tailer } = await openWithTailer({ kept: 5, lines: 2 })
    const first = tailer.run()
    tailer.restart()
    tailer.write(4)
    await reconnect()
    tailer.writeTooFast(7)
    await advance(100)
    expect(rows()).toEqual([
      ...linesOf(first, 1, 2),
      restarted,
      ...linesOf(tailer.run(), 1, 4),
      "2 lines are missing",
      ...linesOf(tailer.run(), 7, 11),
    ])
  })

  test.each(["before", "after"] as const)(
    "stays when lines are missing right %s the restart",
    async (when) => {
      const { tailer } = await openWithTailer({ kept: 5, lines: 2 })
      const first = tailer.run()
      if (when === "before") {
        tailer.breakLater(1, "end")
        tailer.writeTooFast(8)
        await advance(100)
        expect(rows().at(-1)).toBe("3 lines are missing")
      }
      tailer.restart()
      await reconnect()
      tailer.writeTooFast(8)
      await advance(100)

      expect(rows().slice(0, 2)).toEqual(linesOf(first, 1, 2))
      expect(rows().filter((text) => text === restarted)).toHaveLength(1)
      expect(rows().slice(-5)).toEqual(linesOf(tailer.run(), 4, 8))
    }
  )

  test("is told to a page that had no line yet, also after a break", async () => {
    const { tailer } = await openWithTailer()
    tailer.restart()
    await reconnect()
    expect(readState().text).toContain("No lines yet")
    tailer.endStreams()
    await reconnect()
    tailer.write(2)
    await advance(100)
    expect(rows()).toEqual([restarted, ...linesOf(tailer.run(), 1, 2)])
  })

  test("isn't there for a tailer that is reached for the first time", async () => {
    const { answers, hold, streams } = await openTailer("/")
    answers.tailer = failure
    await openPage("Tailer")
    await advance(10_000)
    answers.tailer = hold
    await advance(2000)
    await say(streams[0], hello(), line(1, "one"))
    expect(rows()).toEqual(["gate one"])
  })

  test("doesn't mix up two runs with the same numbers", async () => {
    const { streams } = await openTailer()
    await say(streams[0], hello({ run: "a" }), lineOf("a", 11, "old"))
    streams[0].end()
    await advance(2000)
    await say(
      streams[1],
      hello({ run: "a-1" }),
      lineOf("a-1", 1, "new"),
      lineOf("a-1", 11, "new")
    )
    expect(rows()).toEqual(["gate old", restarted, "gate new", "gate new"])
  })
})

describe("dashed rows and the 2,000 lines", () => {
  test("don't count, and drop off with the line below", async () => {
    const { streams } = await openTailer()
    await say(streams[0], hello(), line(1, "first"), missing)
    await say(streams[0], manyLines(122, 2120))
    expect(rows()).toHaveLength(2001)
    expect(rows().slice(0, 3)).toEqual([
      "gate first",
      "120 lines are missing",
      "gate line 122",
    ])

    await say(streams[0], manyLines(2121, 2121))
    expect(rows()).toHaveLength(2001)
    expect(rows()[0]).toBe("120 lines are missing")
    await say(streams[0], manyLines(2122, 2122))
    expect(rows()).toHaveLength(2000)
    expect(rows()[0]).toBe("gate line 123")
  })

  test("stay at the end under a full page", async () => {
    const { streams } = await openTailer()
    await say(streams[0], hello(), manyLines(1, 2005) + missing)
    expect(rows()).toHaveLength(2001)
    expect(rows()[0]).toBe("gate line 6")
    expect(rows().at(-1)).toBe("120 lines are missing")
  })
})

describe("the page around a dashed row", () => {
  test("tells the time of the last line above it", async () => {
    const { streams } = await openTailer()
    await say(streams[0], hello(), line(1, "one"), missing, alive(30_000))
    expect(readState().header).toContain("Last line 30s ago")
    streams[0].end()
    await advance(0)
    expectLost()
    expect(readState().alerts).toEqual([
      "Can't reach the tailer Last lines from Dec 29, 14:02:07",
    ])
    expect(rows()).toEqual(["gate one", "120 lines are missing"])
  })

  test("has no lines when it is the only one", async () => {
    const { streams } = await openTailer()
    await say(streams[0], hello(), missing)
    expect(readState().header).toBe("Live, 2 sourcesNo lines yet")
    await hideTab()
    expectLoading()
    await showTab()
    await advance(0)
    expectLoading()
    streams[1].end()
    await advance(0)
    expectLost()
    expect(readState().header).toBe("Can't reach the tailerNo lines received")
  })

  test("stays as it is after coming back, with nothing grey", async () => {
    const { streams } = await openTailer("/")
    await openPage("Tailer")
    await say(
      streams[0],
      hello(),
      line(1, "one") + missing + line(122, "two")
    )
    const before = list()!.innerHTML
    for (const way of ways) {
      const [leave, comeBack] = leaving[way]
      await leave()
      await advance(60_000)
      await comeBack()
      expectLoading()
      expect(list()!.innerHTML).toBe(before)
      expect(list()!.closest("[class*='opacity'], [class*='grayscale']")).toBe(
        null
      )
      await say(streams.at(-1)!, hello())
      expect(list()!.innerHTML).toBe(before)
      expectLive()
    }
    expect(streams).toHaveLength(3)
  })

  test("waits five more seconds after each kind of event", async () => {
    const { streams } = await openTailer()
    await say(streams[0], hello())
    let number = 0
    for (const event of ["line", "missing", "line", "missing"]) {
      await advance(4800)
      number += event === "line" ? 1 : 3
      await say(
        streams[0],
        event === "line" ? line(number, "x") : missingLines(3)
      )
      expectLive()
    }
    await advance(4800)
    expectLive()
    await advance(200)
    expectLost()
    expect(streams).toHaveLength(1)
  })
})

test("an interruption after a restart adds no second row", async () => {
  const { streams } = await openTailer()
  await say(streams[0], hello(), line(1, "one"))
  streams[0].end()
  await advance(2000)
  await say(streams[1], hello({ run: nextRun }), lineOf(nextRun, 1, "two"))
  streams[1].end()
  await advance(2000)
  expect(askedAfter(streams[2])).toBe(`${nextRun}-1`)
  await say(streams[2], hello({ run: nextRun }), lineOf(nextRun, 2, "three"))
  expect(rows()).toEqual(["gate one", restarted, "gate two", "gate three"])
})
