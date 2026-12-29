import { screen } from "@testing-library/react"
import { beforeEach, describe, expect, test } from "vitest"
import { advance, hideTab, openPage, showTab } from "./dashboard"
import { expectCurrent, setTimeZone } from "./reading"
import {
  alive,
  expectLive,
  expectLoading,
  expectLost,
  failure,
  hello,
  line,
  missing,
  openTailer,
  readState,
  rows,
  say,
  timeAt,
} from "./tailer"

beforeEach(() => setTimeZone("UTC"))

async function openLost() {
  const page = await openTailer("/")
  page.answers.tailer = failure
  await openPage("Tailer")
  return page
}

describe("the four states", () => {
  test("a quiet tailer is live, however long it is quiet", async () => {
    const { streams } = await openTailer()
    await say(streams[0], hello(), line(1, "one"))
    for (let time = 2000; time <= 720_000; time += 2000) {
      await advance(2000)
      streams[0].send(alive(time))
    }
    await advance(100)

    expectLive()
    expect(readState().header).toBe("Live, 2 sourcesLast line 12m ago")
    expect(rows()).toEqual(["gate one"])
    expect(streams).toHaveLength(1)
  })

  test("a tailer without a line waits for the first one", async () => {
    const { streams } = await openTailer()
    await say(streams[0], hello({ sources: ["gate"] }))
    for (let time = 2000; time <= 20_000; time += 2000) {
      await advance(2000)
      streams[0].send(alive(time))
    }
    await advance(100)

    expectLive()
    expect(readState().header).toBe("Live, 1 sourceNo lines yet")
    expect(readState().text).toContain("Waiting for the first one.")

    await say(streams[0], line(1, "one"))
    expect(rows()).toEqual(["gate one"])
    expect(readState().text).not.toMatch(/No lines yet|Waiting/)
  })

  test("a lost tailer's lines stay, with the time of the last one", async () => {
    const { streams } = await openTailer()
    await say(streams[0], hello(), line(1, "one"))
    streams[0].breakOff()
    await advance(0)

    expectLost()
    expect(rows()).toEqual(["gate one"])
    const { header, alerts, text } = readState()
    expect(header).toBe("Can't reach the tailerLast line at 14:02:07")
    expect(alerts).toEqual([
      "Can't reach the tailer Last lines from Dec 29, 14:02:07",
    ])
    expect(text).not.toMatch(/Live|No lines/)
  })

  test("a tailer that was never reached has no lines", async () => {
    await openLost()

    expectLost()
    expect(rows()).toEqual([])
    const { header, text } = readState()
    expect(header).toBe("Can't reach the tailerNo lines received")
    expect(text).toContain("No lines to show")
    expect(text).not.toMatch(/No lines yet|Last line/)
  })

  test("a tailer lost before its first line has no lines either", async () => {
    const { streams } = await openTailer()
    await say(streams[0], hello())
    streams[0].end()
    await advance(0)

    expectLost()
    expect(readState().header).toContain("No lines received")
    expect(readState().text).not.toContain("No lines yet")
  })
})

describe("the way from one state to another", () => {
  test("the page is loading until hello, which is no error", async () => {
    const { streams } = await openTailer()
    expectLoading()
    await advance(4800)
    expectLoading()
    await say(streams[0], hello())
    expectLive()
  })

  test("a lost page stays lost until the next hello", async () => {
    const { streams } = await openTailer()
    await say(streams[0], hello(), line(1, "one"))
    streams[0].end()
    await advance(2000)
    expect(streams).toHaveLength(2)
    expectLost()
    expect(rows()).toEqual(["gate one"])

    await say(streams[1], hello(), line(1, "one"), line(2, "two"))
    expectLive()
    expect(rows()).toEqual(["gate one", "gate two"])
  })

  test("a page that comes back shows its lines and isn't live yet", async () => {
    const { streams } = await openTailer()
    await say(streams[0], hello(), line(1, "one"))
    await openPage("Checker")
    await advance(60_000)
    await openPage("Tailer")

    expectLoading()
    expect(rows()).toEqual(["gate one"])
    expect(readState().text).not.toMatch(/Live|ago/)

    await say(streams[1], hello(), line(1, "one"))
    expectLive()
    expect(rows()).toEqual(["gate one"])
  })

  test("a page that comes back to a lost tailer keeps its lines", async () => {
    const { streams, answers } = await openTailer()
    await say(streams[0], hello(), line(1, "one"))
    await hideTab()
    answers.tailer = failure
    await showTab()
    await advance(0)

    expectLost()
    expect(rows()).toEqual(["gate one"])
  })
})

describe.each([
  ["a hidden tab", hideTab, showTab],
  ["another page", () => openPage("Checker"), () => openPage("Tailer")],
] as const)("coming back to a lost page from %s", (_, leave, comeBack) => {
  test.each([
    ["with lines", [line(1, "one")], ["gate one"]],
    ["without lines", [], []],
  ])("says that it's loading, %s", async (_, sent, kept) => {
    const { streams, answers, hold } = await openTailer()
    await say(streams[0], hello(), ...sent)
    streams[0].end()
    await advance(0)
    expectLost()

    for (let time = 1; time <= 2; time++) {
      await leave()
      await advance(60_000)
      answers.tailer = hold
      await comeBack()
      expectLoading()
      expect(rows()).toEqual(kept)
      await advance(4800)
      expectLoading()

      await advance(300)
      expectLost()
      expect(rows()).toEqual(kept)
      answers.tailer = failure
      await advance(2000)
      expectLost()
      answers.tailer = hold
      await advance(2000)
      expectLost()
    }

    await say(streams.at(-1)!, hello(), line(1, "one"))
    expectLive()
    expect(rows()).toEqual(["gate one"])
  })
})

describe("five silent seconds", () => {
  test.each([
    ["before hello", []],
    ["after hello", [hello()]],
    ["after a line", [hello(), line(1, "one")]],
    ["after a sign of life", [hello(), alive(0)]],
    ["after a missing event", [hello(), missing]],
    ["in the middle of an event", [hello(), line(1, "one").slice(0, 30)]],
  ])("%s lose the tailer", async (_, pieces) => {
    const { streams, openStreams } = await openTailer()
    pieces.forEach((piece) => streams[0].send(piece))
    await advance(4999)
    expect(readState().alerts).toEqual([])
    expect(openStreams()).toHaveLength(1)

    await advance(2)
    expectLost()
    expect(openStreams()).toEqual([])
  })

  test("without an answer lose the tailer", async () => {
    const page = await openTailer("/")
    page.answers.tailer = () => new Promise<Response>(() => {})
    await openPage("Tailer")
    await advance(4900)
    expectLoading()

    await advance(200)
    expectLost()
    expect(page.openRequests()).toBe(0)
  })

  test("are counted from the last event", async () => {
    const { streams } = await openTailer()
    await say(streams[0], hello())
    for (const event of [alive(0), line(1, "one"), missing, alive(0)]) {
      await advance(4800)
      await say(streams[0], event)
      expectLive()
    }
    expect(streams).toHaveLength(1)
  })
})

describe("the age of the last line", () => {
  test("comes from the tailer's clock and grows by itself", async () => {
    const { streams } = await openTailer()
    await say(
      streams[0],
      hello({ now: timeAt(90_000) }),
      line(1, "one", { read_at: timeAt(60_000) })
    )
    expect(readState().header).toContain("Last line 30s ago")
    await advance(3000)
    expect(readState().header).toContain("Last line 33s ago")

    await say(streams[0], alive(3_660_000))
    expect(readState().header).toContain("Last line 1h ago")
    await say(streams[0], line(2, "two", { read_at: timeAt(3_660_000) }))
    expect(readState().header).toContain("Last line now")
  })

  test("is never in the future", async () => {
    const { streams } = await openTailer()
    await say(streams[0], hello(), line(1, "one", { read_at: timeAt(5000) }))
    expect(readState().header).toContain("Last line now")
  })
})

test("each page says only that its own program can't be reached", async () => {
  const { answers } = await openLost()
  expectLost()

  await openPage("Checker")
  expect(screen.queryByRole("alert")).toBeNull()
  expect(screen.getByRole("main").textContent).not.toContain("Can't reach")
  expectCurrent()

  answers.checker = failure
  await advance(2000)
  expect(screen.getByRole("alert").textContent).toContain("the checker")
  await openPage("Tailer")
  expectLost()
  expect(readState().text).not.toContain("the checker")
})
