import { screen } from "@testing-library/react"
import { describe, expect, test } from "vitest"
import { advance, hideTab, openPage, showTab } from "./dashboard"
import {
  alive,
  askedAfter,
  expectLive,
  expectLoading,
  expectLost,
  hello,
  line,
  lineOf,
  list,
  manyLines,
  openTailer,
  readState,
  restarted,
  rows,
  run,
  say,
  timeAt,
} from "./tailer"

function numbers(from: number, to: number) {
  return Array.from(
    { length: to - from + 1 },
    (_, index) => `gate line ${from + index}`
  )
}

async function countDraws(action: () => Promise<void>) {
  let draws = 0
  const observer = new MutationObserver((changes) => {
    if (changes.some(({ target }) => list()?.contains(target))) {
      draws++
    }
  })
  observer.observe(document.body, { childList: true, subtree: true })
  await action()
  observer.disconnect()
  return draws
}

describe("the lines", () => {
  test("are in the order they came, not sorted", async () => {
    const { streams } = await openTailer()
    await say(
      streams[0],
      hello(),
      line(1, "b 14:02:09", { read_at: timeAt(9000) }),
      line(2, "c 14:02:01", { source: "checker", read_at: timeAt(1000) }),
      line(3, "a 14:02:05", { read_at: timeAt(5000) }),
      line(10, "d"),
      line(11, "d")
    )
    expect(rows()).toEqual([
      "gate b 14:02:09",
      "checker c 14:02:01",
      "gate a 14:02:05",
      "gate d",
      "gate d",
    ])
  })

  test("are the newest 2,000, also of more in one piece", async () => {
    const { streams } = await openTailer()
    await say(streams[0], hello() + manyLines(1, 2500))
    expect(rows()).toEqual(numbers(501, 2500))

    await say(streams[0], manyLines(2501, 2503))
    expect(rows()).toEqual(numbers(504, 2503))
  })

  test("are the newest 2,000 when the limit is passed", async () => {
    const { streams } = await openTailer()
    await say(streams[0], hello(), manyLines(1, 1999))
    expect(rows()).toEqual(numbers(1, 1999))
    await say(streams[0], manyLines(2000, 2000))
    expect(rows()).toEqual(numbers(1, 2000))
    await say(streams[0], manyLines(2001, 2001))
    expect(rows()).toEqual(numbers(2, 2001))
  })
})

describe("a new connection", () => {
  test("adds what comes after the last line and shows none twice", async () => {
    const { streams } = await openTailer()
    await say(streams[0], hello(), manyLines(1, 5))
    await hideTab()
    await showTab()
    await advance(0)
    expect(askedAfter(streams[1])).toBe(`${run}-5`)
    await say(streams[1], hello(), manyLines(6, 7))
    expect(rows()).toEqual(numbers(1, 7))

    streams[1].end()
    await advance(2000)
    expect(askedAfter(streams[2])).toBe(`${run}-7`)
    await say(streams[2], hello(), manyLines(8, 8))
    expect(rows()).toEqual(numbers(1, 8))
  })

  test("to a restarted tailer keeps the lines from before", async () => {
    const { streams } = await openTailer()
    await say(streams[0], hello(), line(1, "before"), line(2, "before"))
    streams[0].end()
    await advance(2000)
    await say(
      streams[1],
      hello({ run: "0198f3c3", sources: ["issuer"] }),
      lineOf("0198f3c3", 1, "after", { source: "issuer" })
    )
    expect(rows()).toEqual([
      "gate before",
      "gate before",
      restarted,
      "issuer after",
    ])
    expect(readState().header).toMatch(/^Live, 1 source(?!s)/)
  })

  test("to a restarted tailer without lines says so at once", async () => {
    const { streams } = await openTailer()
    await say(streams[0], hello(), line(1, "one"))
    streams[0].end()
    await advance(2000)
    await say(streams[1], hello({ run: "0198f3c3" }))
    expect(rows()).toEqual(["gate one", restarted])
    expectLive()

    await say(streams[1], alive(2000))
    expect(rows()).toEqual(["gate one", restarted])
    expectLive()
    expect(readState().header).toContain("Last line 2s ago")
    expect(readState().text).not.toContain("No lines yet")

    await say(
      streams[1],
      lineOf("0198f3c3", 1, "new"),
      lineOf("0198f3c3", 2, "newer")
    )
    expect(rows()).toEqual(["gate one", restarted, "gate new", "gate newer"])
  })

  test("keeps the lines from before, however late its first one", async () => {
    const { streams } = await openTailer()
    await say(streams[0], hello(), manyLines(1, 5))
    const before = list()
    streams[0].end()
    await advance(2000)
    streams[1].send(hello())
    await advance(4000)
    expect(rows()).toEqual(numbers(1, 5))
    expect(readState().text).not.toContain("No lines")

    await say(streams[1], manyLines(6, 6))
    expect(rows()).toEqual(numbers(1, 6))
    await say(streams[1], alive(6000), manyLines(7, 7))
    expect(rows()).toEqual(numbers(1, 7))
    expect(list()).toBe(before)
  })

  test("that breaks right after hello keeps the lines, each time", async () => {
    const { streams } = await openTailer()
    await say(streams[0], hello(), manyLines(1, 5))
    streams[0].end()
    for (const [number, wait] of [0, 50, 100, 1000].entries()) {
      await advance(2000)
      expect(askedAfter(streams[number + 1])).toBe(`${run}-5`)
      streams[number + 1].send(hello())
      await advance(wait)
      streams[number + 1].breakOff()
      await advance(0)
      expectLost()
      expect(rows()).toEqual(numbers(1, 5))
    }

    await advance(2000)
    await say(streams[5], hello(), manyLines(6, 6))
    expect(rows()).toEqual(numbers(1, 6))
  })

  test.each([0, 50, 100])(
    "keeps the lines when the tab is hidden %i ms after hello",
    async (wait) => {
      const { streams } = await openTailer()
      await say(streams[0], hello(), manyLines(1, 5))
      for (const number of [1, 2]) {
        await hideTab()
        await showTab()
        await advance(0)
        streams[number].send(hello())
        await advance(wait)
      }
      await hideTab()
      expect(rows()).toEqual(numbers(1, 5))

      await showTab()
      await advance(0)
      expectLoading()
      expect(rows()).toEqual(numbers(1, 5))
      expect(askedAfter(streams[3])).toBe(`${run}-5`)
      await say(streams[3], hello(), manyLines(6, 6))
      expect(rows()).toEqual(numbers(1, 6))
    }
  )

  test("goes on from a full page, which stays at 2,000", async () => {
    const { streams } = await openTailer()
    await say(streams[0], hello() + manyLines(1, 2000))
    streams[0].end()
    await advance(2000)
    await say(streams[1], hello())
    expect(rows()).toEqual(numbers(1, 2000))
    await say(streams[1], manyLines(2001, 2010))
    expect(rows()).toEqual(numbers(11, 2010))
    await say(streams[1], manyLines(2011, 3700))
    expect(rows()).toEqual(numbers(1701, 3700))
  })
})

describe("the page isn't drawn once for each line", () => {
  test("with 200 lines a second", async () => {
    const { streams } = await openTailer()
    await say(streams[0], hello(), line(1, "line 1"))
    const draws = await countDraws(async () => {
      for (let number = 2; number <= 201; number++) {
        streams[0].send(line(number, `line ${number}`))
        await advance(5)
      }
      await advance(100)
    })
    expect(rows()).toEqual(numbers(1, 201))
    expect(draws).toBeGreaterThanOrEqual(5)
    expect(draws).toBeLessThanOrEqual(12)
  })

  test("with 2,000 lines in many pieces", async () => {
    const { streams } = await openTailer()
    await say(streams[0], hello() + manyLines(1, 1))
    const draws = await countDraws(async () => {
      for (let number = 2; number <= 2000; number += 10) {
        streams[0].send(manyLines(number, Math.min(number + 9, 2000)))
        await advance(1)
      }
      await advance(100)
    })
    expect(rows()).toEqual(numbers(1, 2000))
    expect(draws).toBeGreaterThanOrEqual(1)
    expect(draws).toBeLessThanOrEqual(3)
  })
})

describe("a text", () => {
  test.each([
    ["markup", '<script>window.ran = 1</script><img src=x onerror="ran=1">'],
    ["entities", "a &amp; b & c &lt;b&gt; &#0;"],
    ["control characters", "\u001b[31mred\u001b[0m \u0000 \u0007 \u007f \r end"],
    ["spaces and tabs", "  a\t\tb   c  "],
    ["line separators", "a\u2028b\u2029c"],
    ["other writing", "\u202eabc\u202c עברית 🐝"],
    ["the stream's own words", 'data: {"text": "x"}\\n\\nevent: hello'],
    ["nothing", ""],
    ["16 KB", "x".repeat(16 * 1024 - 4) + " end"],
  ])("with %s is shown unchanged", async (_, text) => {
    const { streams } = await openTailer()
    await say(streams[0], hello(), line(1, text), line(2, "next"))

    expect(rows()).toEqual([`gate ${text}`, "gate next"])
    expect(
      screen.getByRole("main").querySelector("script, img, b, a")
    ).toBeNull()
    expect("ran" in window).toBe(false)
    expectLive()
  })

  test("that the tailer escapes in its JSON is shown as it was", async () => {
    const { streams } = await openTailer()
    const escaped = line(1, "<b> & </b>")
      .replaceAll("<", "\\u003c")
      .replaceAll(">", "\\u003e")
      .replaceAll("&", "\\u0026")
    await say(streams[0], hello(), escaped)
    expect(rows()).toEqual(["gate <b> & </b>"])
  })

  test("says that it was cut only when it was", async () => {
    const { streams } = await openTailer()
    const long = "x".repeat(16 * 1024)
    await say(
      streams[0],
      hello(),
      line(1, long, { cut: true }),
      line(2, long, { cut: false }),
      line(3, long)
    )
    expect(rows()).toEqual([
      `gate ${long}Cut at 16 KB`,
      `gate ${long}`,
      `gate ${long}`,
    ])
  })
})

describe("the list", () => {
  const rowHeight = 22
  const bannerHeight = 36

  function layOut(element: HTMLElement) {
    let position = element.scrollTop
    let available = 220
    const isHidden = () => element.closest("[style*='display: none']") !== null
    const height = () =>
      isHidden()
        ? 0
        : available -
          (document.querySelector("[role=alert]") ? bannerHeight : 0)
    const end = () => Math.max(0, element.scrollHeight - element.clientHeight)
    Object.defineProperties(element, {
      clientHeight: { get: height },
      scrollHeight: {
        get: () =>
          isHidden() ? 0 : element.querySelectorAll("li").length * rowHeight,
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
    const setHeight = (value: number) => {
      available = value
    }
    return { element, end, setHeight }
  }

  async function openList(count = 50) {
    const page = await openTailer()
    await say(page.streams[0], hello(), manyLines(1, count))
    const layout = layOut(list()!)
    const { element, end } = layout
    await say(page.streams[0], manyLines(count + 1, count + 1))
    expect(element.scrollTop).toBe(end())
    return { ...page, ...layout }
  }

  function scrollTo(element: HTMLElement, position: number) {
    element.scrollTop = position
    element.dispatchEvent(new Event("scroll"))
  }

  test("follows the newest line until someone scrolls up", async () => {
    const { streams, element, end } = await openList()
    scrollTo(element, 300)
    await say(streams[0], manyLines(52, 52))
    expect(element.scrollTop).toBe(300)

    scrollTo(element, end())
    await say(streams[0], manyLines(53, 53))
    expect(element.scrollTop).toBe(end())
  })

  test("isn't moved when the event of a scroll hasn't come yet", async () => {
    const { streams, element, end } = await openList()
    element.scrollTop = 300
    await say(streams[0], manyLines(52, 52))
    expect(element.scrollTop).toBe(300)
    element.dispatchEvent(new Event("scroll"))
    await say(streams[0], manyLines(53, 53))
    expect(element.scrollTop).toBe(300)

    element.scrollTop = end()
    await say(streams[0], manyLines(54, 60))
    expect(element.scrollTop).toBe(end())
  })

  test("keeps following when an old scroll event comes late", async () => {
    const { streams, element, end } = await openList()
    streams[0].send(manyLines(52, 60))
    await advance(100)
    element.dispatchEvent(new Event("scroll"))
    await say(streams[0], manyLines(61, 90))
    element.dispatchEvent(new Event("scroll"))
    expect(element.scrollTop).toBe(end())
  })

  test("follows on when it scrolls sideways", async () => {
    const { streams, element, end } = await openList()
    element.scrollLeft = 500
    element.dispatchEvent(new Event("scroll"))
    await say(streams[0], manyLines(52, 60))
    expect(element.scrollTop).toBe(end())
    expect(element.scrollLeft).toBe(500)
  })

  test.each([110, 440])(
    "follows on after a resize to %i, and stays when scrolled up",
    async (height) => {
      const { streams, element, end, setHeight } = await openList()
      setHeight(height)
      window.dispatchEvent(new Event("resize"))
      expect(element.scrollTop).toBe(end())
      await say(streams[0], manyLines(52, 60))
      expect(element.scrollTop).toBe(end())

      element.scrollTop = 300
      setHeight(220)
      window.dispatchEvent(new Event("resize"))
      expect(element.scrollTop).toBe(300)
    }
  )

  test("follows, or stays, while lines drop off at 2,000", async () => {
    const { streams, element, end } = await openList(1998)
    await say(streams[0], manyLines(2000, 2010))
    expect(rows()).toHaveLength(2000)
    expect(element.scrollTop).toBe(end())
    await say(streams[0], manyLines(2011, 2020))
    expect(element.scrollTop).toBe(end())

    element.scrollTop = 300
    await say(streams[0], manyLines(2021, 2030))
    expect(rows()).toEqual(numbers(21, 2020))
    expect(element.scrollTop).toBe(300)
  })

  test("follows on after a loss and a new connection", async () => {
    const { streams, element, end } = await openList()
    streams[0].end()
    await advance(0)
    expect(element.scrollTop).toBe(end())
    await advance(2000)
    await say(streams[1], hello(), manyLines(52, 55))
    expect(element.scrollTop).toBe(end())
    await say(streams[1], manyLines(56, 80))
    expect(element.scrollTop).toBe(end())
  })

  test("is where it was scrolled to when the page comes back", async () => {
    const { streams, element } = await openList()
    scrollTo(element, 300)
    await openPage("Checker")
    element.dispatchEvent(new Event("scroll"))
    window.dispatchEvent(new Event("resize"))
    await openPage("Tailer")
    expect(list()).toBe(element)
    expect(element.scrollTop).toBe(300)

    await say(streams[1], hello(), manyLines(52, 60))
    expect(list()).toBe(element)
    expect(element.scrollTop).toBe(300)
  })

  test("follows on when the page comes back, also to a smaller window", async () => {
    const { streams, element, end, setHeight } = await openList()
    await openPage("Checker")
    setHeight(110)
    window.dispatchEvent(new Event("resize"))
    await openPage("Tailer")
    expect(element.scrollTop).toBe(end())
    await say(streams[1], hello(), manyLines(52, 60))
    expect(element.scrollTop).toBe(end())
  })
})
