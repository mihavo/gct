import { screen } from "@testing-library/react"
import { describe, expect, test } from "vitest"
import { advance, hideTab, openPage, showTab } from "./dashboard"
import {
  expectLive,
  hello,
  line,
  list,
  manyLines,
  openTailer,
  readState,
  rows,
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
  test("replaces the lines and shows none twice", async () => {
    const { streams } = await openTailer()
    await say(streams[0], hello(), manyLines(1, 5))
    await hideTab()
    await showTab()
    await advance(0)
    await say(streams[1], hello() + manyLines(3, 5), manyLines(6, 7))
    expect(rows()).toEqual(numbers(3, 7))

    streams[1].end()
    await advance(2000)
    await say(streams[2], hello(), manyLines(5, 8))
    expect(rows()).toEqual(numbers(5, 8))
  })

  test("to a restarted tailer shows the lines of the new run", async () => {
    const { streams } = await openTailer()
    await say(streams[0], hello(), line(1, "before"), line(2, "before"))
    streams[0].end()
    await advance(2000)
    await say(
      streams[1],
      hello({ run: "0198f3c3", sources: ["issuer"] }),
      line(1, "after", { source: "issuer" }).replace("0198f3c2", "0198f3c3")
    )
    expect(rows()).toEqual(["issuer after"])
    expect(readState().header).toMatch(/^Live, 1 source(?!s)/)
  })

  test("to a tailer without lines leaves none from before", async () => {
    const { streams } = await openTailer()
    await say(streams[0], hello(), line(1, "one"))
    streams[0].end()
    await advance(2000)
    await say(streams[1], hello({ run: "0198f3c3" }))
    expect(rows()).toEqual([])
    expect(readState().text).toContain("No lines yet")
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
    expect(draws).toBeLessThanOrEqual(20)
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
    expect(draws).toBeLessThanOrEqual(5)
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
  function giveHeight(element: HTMLElement) {
    Object.defineProperties(element, {
      scrollHeight: { configurable: true, value: 1000 },
      clientHeight: { configurable: true, value: 200 },
    })
  }

  function scrollTo(element: HTMLElement, position: number) {
    element.scrollTop = position
    element.dispatchEvent(new Event("scroll"))
  }

  test("is where it was scrolled to when the page comes back", async () => {
    const { streams } = await openTailer()
    await say(streams[0], hello(), manyLines(1, 50))
    const before = list()!
    giveHeight(before)
    scrollTo(before, 300)
    await openPage("Checker")
    await openPage("Tailer")
    await say(streams[1], hello() + manyLines(1, 51))

    expect(list()).toBe(before)
    expect(before.scrollTop).toBe(300)
  })

  test("follows the newest line until someone scrolls up", async () => {
    const { streams } = await openTailer()
    await say(streams[0], hello(), manyLines(1, 50))
    const lines = list()!
    giveHeight(lines)
    await say(streams[0], manyLines(51, 51))
    expect(lines.scrollTop).toBe(1000)

    scrollTo(lines, 300)
    await say(streams[0], manyLines(52, 52))
    expect(lines.scrollTop).toBe(300)

    scrollTo(lines, 800)
    await say(streams[0], manyLines(53, 53))
    expect(lines.scrollTop).toBe(1000)
  })
})
