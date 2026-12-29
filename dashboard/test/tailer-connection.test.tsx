import { cleanup } from "@testing-library/react"
import { describe, expect, test, vi } from "vitest"
import {
  advance,
  goBack,
  goForward,
  hideTab,
  openPage,
  showTab,
} from "./dashboard"
import {
  alive,
  askedAfter,
  expectLive,
  expectLoading,
  expectLost,
  failure,
  hello,
  line,
  missing,
  openTailer,
  rows,
  run,
  say,
} from "./tailer"

const waysOut = {
  "a hidden tab": hideTab,
  "another page": () => openPage("Checker"),
  "the back button": goBack,
}

const waysBack = {
  "a hidden tab": showTab,
  "another page": () => openPage("Tailer"),
  "the back button": goForward,
}

const ways = Object.keys(waysOut) as (keyof typeof waysOut)[]

async function openFromChecker() {
  const page = await openTailer("/")
  await openPage("Tailer")
  return page
}

function letEndedStreamsGoOn() {
  const ask = fetch
  vi.stubGlobal("fetch", (input: string | URL, init: RequestInit = {}) =>
    ask(
      input,
      String(input).startsWith("/api/lines") ? { ...init, signal: null } : init
    )
  )
}

describe("leaving the page", () => {
  test.each(ways)("ends the stream: %s", async (way) => {
    const { streams, openStreams, openRequests } = await openFromChecker()
    await say(streams[0], hello(), line(1, "one"))
    await waysOut[way]()
    await advance(0)

    expect(openStreams()).toEqual([])
    await advance(60_000)
    expect(streams).toHaveLength(1)
    expect(openRequests()).toBe(0)

    await waysBack[way]()
    await advance(0)
    expect(streams).toHaveLength(2)
    expect(openStreams()).toHaveLength(1)
    expect(askedAfter(streams[1])).toBe(`${run}-1`)
    await say(streams[1], hello(), line(2, "two"))
    expect(rows()).toEqual(["gate one", "gate two"])
    expectLive()
  })

  test.each(ways)("ends the wait for the next try: %s", async (way) => {
    const { asked, answers, hold, openStreams } = await openTailer("/")
    answers.tailer = failure
    await openPage("Tailer")
    await advance(1500)
    await waysOut[way]()
    await advance(60_000)
    expect(asked).toHaveLength(1)

    await waysBack[way]()
    await advance(0)
    expect(asked).toHaveLength(2)
    expectLost()
    await waysOut[way]()
    answers.tailer = hold
    await waysBack[way]()
    await advance(4000)
    expect(asked).toHaveLength(3)
    expect(openStreams()).toHaveLength(1)
  })

  test("ends a request that has no answer yet", async () => {
    const { answers, openRequests } = await openTailer("/")
    answers.tailer = () => new Promise<Response>(() => {})
    await openPage("Tailer")
    expect(openRequests()).toBe(1)
    await hideTab()
    await advance(0)
    expect(openRequests()).toBe(0)
  })

  test("for good leaves nothing behind", async () => {
    const { streams, openStreams, openRequests } = await openTailer()
    await say(streams[0], hello(), line(1, "one"))
    cleanup()
    await advance(0)
    expect(vi.getTimerCount()).toBe(0)
    await advance(60_000)

    expect(openStreams()).toEqual([])
    expect(openRequests()).toBe(0)
    expect(streams).toHaveLength(1)
  })

  test("keeps a line that came just before", async () => {
    const { streams } = await openTailer()
    await say(streams[0], hello(), line(1, "one"))
    streams[0].send(line(2, "two"))
    await advance(10)
    await hideTab()

    expect(rows()).toEqual(["gate one", "gate two"])
    expectLoading()
  })
})

describe("a hidden tab", () => {
  test("asks for nothing when the page is opened in it", async () => {
    const { streams } = await openTailer("/")
    await hideTab()
    await openPage("Tailer")
    await advance(60_000)
    expect(streams).toEqual([])

    await showTab()
    await advance(0)
    expect(streams).toHaveLength(1)
  })

  test("that is shown again on another page asks for no lines", async () => {
    const { streams, openStreams } = await openFromChecker()
    await openPage("Checker")
    await hideTab()
    await showTab()
    await advance(10_000)
    expect(streams).toHaveLength(1)
    expect(openStreams()).toEqual([])
  })

  test("that is reported as shown twice opens one stream", async () => {
    const { streams, openStreams } = await openTailer()
    await showTab()
    await showTab()
    await advance(0)
    expect(streams).toHaveLength(1)
    await hideTab()
    await hideTab()
    await showTab()
    await showTab()
    await advance(0)
    expect(streams).toHaveLength(2)
    expect(openStreams()).toHaveLength(1)
  })
})

describe("a lost connection", () => {
  test.each(["end", "breakOff"] as const)(
    "is tried again after about two seconds: %s",
    async (how) => {
      const { streams, openStreams } = await openTailer()
      await say(streams[0], hello())
      streams[0][how]()
      await advance(1900)
      expect(streams).toHaveLength(1)
      await advance(200)
      expect(streams).toHaveLength(2)
      expect(openStreams()).toHaveLength(1)
    }
  )

  test("is tried again after five silent seconds, one stream at a time", async () => {
    const { streams, openStreams } = await openTailer()
    for (let time = 0; time < 60_000; time += 500) {
      await advance(500)
      expect(openStreams().length).toBeLessThanOrEqual(1)
    }
    expect(streams.length).toBeGreaterThanOrEqual(8)
    expect(streams.length).toBeLessThanOrEqual(9)
  })

  test.each([
    ["answers with an error", failure],
    ["ends at once", () => new Response("")],
    ["ends after hello", () => new Response(hello())],
    ["sends nonsense", () => new Response("event: hello\ndata: x\n\n")],
    ["refuses", () => Promise.reject(new TypeError("fetch failed"))],
  ])(
    "is tried about every two seconds while the tailer %s",
    async (_, answer) => {
      const page = await openTailer("/")
      const { asked, answers, streams, openRequests } = page
      answers.tailer = answer
      await openPage("Tailer")
      await advance(20_000)

      expect(asked.length).toBeGreaterThanOrEqual(9)
      for (let number = 1; number < asked.length; number++) {
        expect(asked[number] - asked[number - 1]).toBeGreaterThanOrEqual(1900)
      }
      expect(openRequests()).toBe(0)
      expectLost()

      answers.tailer = page.hold
      await advance(2100)
      await say(streams[0], hello(), line(1, "one"))
      expectLive()
      expect(rows()).toEqual(["gate one"])
    }
  )

  test("to the dashboard's own server is tried again too", async () => {
    const { streams, stopServer, startServer } = await openTailer()
    await say(streams[0], hello(), line(1, "one"))
    stopServer()
    await advance(10_000)
    expectLost()
    expect(rows()).toEqual(["gate one"])
    expect(streams).toHaveLength(1)

    startServer()
    await advance(2100)
    expect(askedAfter(streams[1])).toBe(`${run}-1`)
    await say(streams[1], hello(), line(2, "two"))
    expectLive()
    expect(rows()).toEqual(["gate one", "gate two"])
  })
})

describe("quickly after each other", () => {
  test("leaving and coming back keep one stream", async () => {
    const { streams, openStreams, openRequests } = await openFromChecker()
    for (let time = 0; time < 3; time++) {
      for (const way of ways) {
        await waysOut[way]()
        await waysBack[way]()
        await advance(0)
        expect(openStreams()).toHaveLength(1)
      }
    }
    await advance(4000)
    expect(openRequests()).toBe(1)
    expect(openStreams()).toEqual([streams.at(-1)])
    await say(streams.at(-1)!, hello(), line(1, "one"))
    expect(rows()).toEqual(["gate one"])
  })

  test.each(["end", "breakOff"] as const)(
    "a stream's %s and a hidden tab leave nothing behind",
    async (how) => {
      const { streams, openStreams } = await openTailer()
      await say(streams[0], hello(), line(1, "one"))
      streams[0][how]()
      await hideTab()
      await advance(60_000)
      expect(streams).toHaveLength(1)

      await showTab()
      await advance(4000)
      expect(streams).toHaveLength(2)
      expect(openStreams()).toHaveLength(1)
    }
  )

  test("a hidden tab just before the fifth silent second is no error", async () => {
    const { streams, openStreams } = await openTailer()
    await say(streams[0], hello(), line(1, "one"))
    await advance(4890)
    await hideTab()
    await showTab()
    await advance(4000)

    expectLoading()
    expect(streams).toHaveLength(2)
    expect(openStreams()).toHaveLength(1)
    await say(streams[1], hello())
    expectLive()
  })
})

describe("a late event of an ended stream never reaches the page", () => {
  test.each(["a hidden tab", "another page"] as const)(
    "after %s",
    async (way) => {
      const { streams } = await openTailer("/")
      letEndedStreamsGoOn()
      await openPage("Tailer")
      await say(streams[0], hello(), line(1, "one"))
      await waysOut[way]()
      await waysBack[way]()
      await advance(0)
      expect(streams).toHaveLength(2)

      await say(streams[0], line(2, "late"), hello(), line(3, "later"))
      expectLoading()
      expect(rows()).toEqual(["gate one"])

      await say(streams[1], hello(), line(2, "two"))
      await say(streams[0], line(3, "latest"))
      expect(rows()).toEqual(["gate one", "gate two"])

      await waysOut[way]()
      await waysBack[way]()
      await advance(0)
      expect(streams).toHaveLength(3)
      expect(askedAfter(streams[2])).toBe(`${run}-2`)
      await say(streams[1], line(3, "late"), missing, hello({ run: "other" }))
      expectLoading()
      expect(rows()).toEqual(["gate one", "gate two"])

      await say(streams[2], hello())
      streams[0].end()
      streams[1].end()
      await advance(4000)
      expectLive()
      expect(streams).toHaveLength(3)
      streams[2].end()
    }
  )

  test("after five silent seconds", async () => {
    const { streams } = await openTailer("/")
    letEndedStreamsGoOn()
    await openPage("Tailer")
    await say(streams[0], hello(), line(1, "one"))
    await advance(5000)
    expectLost()

    await say(streams[0], line(2, "late"), alive(5000), hello())
    expectLost()
    expect(rows()).toEqual(["gate one"])

    streams[0].end()
    await advance(2000)
    expect(streams).toHaveLength(2)
    streams[1].end()
  })
})
