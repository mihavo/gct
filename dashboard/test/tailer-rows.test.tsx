import { screen, within } from "@testing-library/react"
import { describe, expect, test } from "vitest"
import { advance } from "./dashboard"
import { checkerTable, gateLines, otherLines, time } from "./log-lines"
import {
  asOnScreen,
  createDice,
  expectLive,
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

const maxText = 16 * 1024
const cutLabel = "Cut at 16 KB"

async function show(...texts: string[]) {
  const { streams } = await openTailer()
  await say(
    streams[0],
    hello() + texts.map((text, index) => line(index + 1, text)).join("")
  )
  return rowElements()
}

async function showOnScreen(rest: string) {
  const [row] = await show(`${time} INFO ${rest}`)
  expect(row.textContent).toBe(`gate ${time} INFO ${rest}`)
  const seen = asOnScreen(row)
  const start = `gate ${time} INFO `
  expect(seen.slice(0, start.length)).toBe(start)
  return seen.slice(start.length)
}

function look(row: HTMLElement, word: string) {
  return {
    row: row.className,
    label: within(row).getByText(word, { exact: true }).className,
  }
}

describe("a row", () => {
  test("has the whole text of every real line as written", async () => {
    const texts = [
      ...[...gateLines, ...otherLines].map(({ text }) => text),
      ...checkerTable.slice(1),
    ]
    await show(...texts)
    expect(rows()).toEqual(texts.map((text) => `gate ${text}`))
    expectLive()
  })

  test("shows the parts of every real line apart from each other", async () => {
    const lines = [...gateLines, ...otherLines]
    const shown = await show(...lines.map(({ text }) => text))
    for (const [index, { level, message, fields }] of lines.entries()) {
      const row = shown[index]
      const textsOf = (selector: string) =>
        [...row.querySelectorAll(selector)].map(
          ({ textContent }) => textContent
        )
      const keys = fields.map(([key, value]) =>
        key === "RequestID" ? `${key}=${value}` : `${key}=`
      )
      expect(textsOf("bdi")).toContain(message)
      expect(textsOf("span")).toEqual([
        "gate",
        time,
        ...(level ? [level] : []),
        ...keys,
      ])
    }
  })

  test("has the whole text of made-up lines", async () => {
    const roll = createDice(1400)
    const pieces = [
      ...["a", " ", "  ", "=", '"', "\\", '\\"', "\t", " k=v", ' k="', '" '],
      ...["RequestID=1", " RequestID=2 ", " WARN ", "🐝", "שלום", "\u202e"],
      ...["<b>", "&amp;", "\u2028", " "],
    ]
    const texts = Array.from({ length: 1500 }, () => {
      const start = ["", `${time} `, `${time} WARN `, `${time} ERROR m `]
      const body = Array.from(
        { length: roll(14) },
        () => pieces[roll(pieces.length)]
      )
      return start[roll(start.length)] + body.join("")
    })
    await show(...texts)
    expect(rows()).toEqual(texts.map((text) => `gate ${text}`))
  })

  test("shows markup in every part only as text", async () => {
    const script = "<script>window.ran=1</script>"
    const image = '"<img src=x onerror=\\"window.ran=1\\">"'
    const fields = `<b>=${script} RequestID=${script} ${image}=${image}`
    const text = `${time} WARN ${script} ${fields}`
    const [row] = await show(text)
    expect(row.textContent).toBe(`gate ${text}`)
    expect(row.querySelector("script, img, b")).toBeNull()
    expect("ran" in window).toBe(false)
  })

  test("keeps text in other directions inside the message", async () => {
    const message = "\u202eabc שלום"
    const [row] = await show(`${time} WARN ${message} a=1`)
    const isolated = [...row.querySelectorAll("bdi")].map(
      ({ textContent }) => textContent
    )
    expect(isolated).toContain(message)
  })
})

describe("the request ID", () => {
  test.each([
    ["first", "m RequestID=1 a=2 b=3", "m a=2 b=3 RequestID=1"],
    ["in the middle", "m a=2 RequestID=1 b=3", "m a=2 b=3 RequestID=1"],
    ["last", "m a=2 b=3 RequestID=1", "m a=2 b=3 RequestID=1"],
    ["alone", "m RequestID=1", "m RequestID=1"],
    ["missing", "m a=2 b=3", "m a=2 b=3"],
    [
      "twice in a row",
      "m RequestID=1 RequestID=2 a=3",
      "m a=3 RequestID=1 RequestID=2",
    ],
    ["quoted", 'm RequestID="1 a=2" b=3', 'm b=3 RequestID="1 a=2"'],
    ["in the message", "m RequestID=1 is new a=2", "m RequestID=1 is new a=2"],
    ["in a value", 'm a="RequestID=1 " b=2', 'm a="RequestID=1 " b=2'],
    [
      "only similar",
      "m requestid=1 RequestID2=2 a=3",
      "m requestid=1 RequestID2=2 a=3",
    ],
  ])("%s is at the end of the row", async (_, rest, seen) => {
    expect(await showOnScreen(rest)).toBe(seen)
  })

  test("that is there twice is at the end both times", async () => {
    const seen = await showOnScreen("m RequestID=1 a=3 RequestID=2 b=4 c=5")
    const [message, a, b, c, ...ids] = seen.split(" ")
    expect([message, a, b, c]).toEqual(["m", "a=3", "b=4", "c=5"])
    expect(ids.sort()).toEqual(["RequestID=1", "RequestID=2"])
  })

  test("is at the end of every real line that has one", async () => {
    const withId = gateLines.filter(({ text }) => text.includes("RequestID="))
    expect(withId.length).toBeGreaterThanOrEqual(5)
    const shown = await show(...withId.map(({ text }) => text))
    for (const [index, { text, fields }] of withId.entries()) {
      const id = ` RequestID=${fields[0][1]}`
      expect(fields[0][0]).toBe("RequestID")
      expect(asOnScreen(shown[index])).toBe(`gate ${text.replace(id, "")}${id}`)
    }
  })

  test("in a cut line is followed only by the text about the cut", async () => {
    const { streams } = await openTailer()
    const text = `${time} WARN m RequestID=1 a=2`
    await say(streams[0], hello(), line(1, text, { cut: true }))
    expect(rows()).toEqual([`gate ${text}${cutLabel}`])
    expect(asOnScreen(rowElements()[0])).toBe(
      `gate ${time} WARN m a=2 RequestID=1${cutLabel}`
    )
  })
})

describe("the request ID stays in its place", () => {
  const fifty = " a=1".repeat(50)

  test.each([
    ["inside a key", "m RequestID=1 route=orders er"],
    ["right after a key", "m RequestID=1 route=orders err="],
    ["after a space", "m RequestID=1 route=orders "],
    ["inside a quoted value", 'm RequestID=1 route=orders err="a b=2'],
    ["inside the value of a quoted key", 'm RequestID=1 "my key"="a b=2'],
    ["inside a quoted key", 'm RequestID=1 route=orders "my k'],
  ])("in a line cut %s", async (_, rest) => {
    const { streams } = await openTailer()
    const text = `${time} WARN ${rest}`
    await say(streams[0], hello(), line(1, text, { cut: true }))
    expect(rows()).toEqual([`gate ${text}${cutLabel}`])
    expect(asOnScreen(rowElements()[0])).toBe(`gate ${text}${cutLabel}`)
  })

  test.each([
    ["more than 50 fields", `m RequestID=1${fifty}`],
    ["two spaces after it", "m RequestID=1  a=2 b=3"],
    ["two spaces later", "m RequestID=1 a=2  b=3"],
    ["a tab between fields", "m RequestID=1 a=2\tb=3"],
    ["a tab in a value", 'm RequestID=1 k="a\tb" z=1'],
    ["a tab in its own value", 'm RequestID="a\tb" k=v z=1'],
    ["a line separator", 'm RequestID=1 k="a\u2029b" z=1'],
    ["a character that turns the text", "m RequestID=1 a=x\u202ey z=1"],
    ["one that ends an isolated part", "m RequestID=1 a=x\u2069y z=1"],
    ["a value for a quoted key that isn't closed", 'm "k"="a RequestID=1 b=2'],
  ])("with %s", async (_, rest) => {
    expect(await showOnScreen(rest)).toBe(rest)
  })

  test("and the whole end is in one isolated part then", async () => {
    const texts = ['k="a\tb" z=1', "a=x\u202ey z=1", "a=x\u2067y", "a=\u2069"]
    const shown = await show(
      ...texts.map((fields) => `${time} WARN m RequestID=1 ${fields}`)
    )
    expect(
      shown.map((row) =>
        [...row.querySelectorAll("bdi")].map(({ textContent }) => textContent)
      )
    ).toEqual(texts.map((fields) => [`m RequestID=1 ${fields}`]))
  })

  test("but not with a tab only in the message, or 50 fields", async () => {
    const others = " a=1".repeat(49)
    const shown = await show(
      `${time} WARN m\tn RequestID=1 a=2`,
      `${time} WARN m RequestID=1${others}`
    )
    expect(shown.map(asOnScreen)).toEqual([
      `gate ${time} WARN m\tn a=2 RequestID=1`,
      `gate ${time} WARN m${others} RequestID=1`,
    ])
  })
})

describe("the level", () => {
  test("WARN and ERROR stand out by their row and their label", async () => {
    const [info, warn, error] = await show(
      `${time} INFO m`,
      `${time} WARN m`,
      `${time} ERROR m`
    )
    const looks = [look(info, "INFO"), look(warn, "WARN"), look(error, "ERROR")]
    expect(new Set(looks.map(({ row }) => row)).size).toBe(3)
    expect(new Set(looks.map(({ label }) => label)).size).toBe(3)
    expect(looks[1].row).toContain("unknown")
    expect(looks[1].label).toContain("unknown")
    expect(looks[2].row).toContain("destructive")
    expect(looks[2].label).toContain("destructive")
  })

  test("doesn't stand out for words that aren't one", async () => {
    const [info, ...others] = await show(
      `${time} INFO m`,
      `${time} DEBUG m`,
      `${time} INFO+2 m`,
      `${time} WARNING m`,
      `${time} a WARN m`,
      `${time} INFO WARN ERROR m`,
      "WARN m",
      "ERROR m level=ERROR"
    )
    for (const row of others) {
      expect(row.className, row.textContent!).toBe(info.className)
      expect(within(row).queryByText(/^(WARN|ERROR)$/)).toBeNull()
    }
  })
})

describe("a cut line", () => {
  const id = "RequestID=1"
  const fill = (start: string, end: string) =>
    start + "x".repeat(maxText - start.length - end.length) + end

  test.each([
    ["inside the date", "2026/12/2"],
    ["right after the date", time],
    ["inside the level", `${time} WAR`],
    ["right after the level", `${time} WARN`],
    ["inside the message", fill(`${time} WARN m`, "")],
    ["inside a key", fill(`${time} WARN m ${id} a=`, " ke")],
    ["right after a key", fill(`${time} WARN m ${id} a=`, " key=")],
    ["inside a value", fill(`${time} WARN m ${id} a=`, "")],
    ["right after a quote", fill(`${time} WARN m ${id} a=`, ' b="')],
    ["inside a quoted value", fill(`${time} WARN m ${id} err="b=2 `, " c=3")],
    ["right after a backslash", fill(`${time} WARN m ${id} err="`, " \\")],
    ["after an escaped quote", fill(`${time} WARN m ${id} err="`, ' \\"')],
    ["inside a character", fill(`${time} WARN m ${id} err="`, " \ufffd")],
  ])("that ends %s keeps its text and says so", async (_, text) => {
    const { streams } = await openTailer()
    await say(
      streams[0],
      hello(),
      line(1, text, { cut: true }),
      line(2, "next")
    )
    expect(rows()).toEqual([`gate ${text}${cutLabel}`, "gate next"])
    expect(screen.getByText(cutLabel, { exact: true })).toBeTruthy()
  })

  test.each([' b=\\"', "b=2 c=3", "\\", '\\"'])(
    "that ends in an open value with %j stays in the written order",
    async (end) => {
      const text = fill(`${time} WARN m ${id} a=2 err="`, ` ${end}`)
      const [row] = await show(text)
      expect(asOnScreen(row)).toBe(`gate ${text}`)
    }
  )
})

describe("many fields", () => {
  function text(count: number) {
    const fields = Array.from({ length: count }, (_, index) => `k${index}=v`)
    return `${time} INFO m ${fields.join(" ")}`
  }

  test("are apart up to 50, and more don't fill the page", async () => {
    const texts = [49, 50, 51, 3000].map(text)
    const shown = await show(...texts)
    expect(rows()).toEqual(texts.map((text) => `gate ${text}`))
    const [fewer, most, tooMany, wayTooMany] = shown.map(
      (row) => row.querySelectorAll("*").length
    )
    expect(most).toBeGreaterThan(fewer)
    expect(tooMany).toBeLessThan(10)
    expect(wayTooMany).toBe(tooMany)
  })
})

test("the dashed rows between split lines are as before", async () => {
  const { streams } = await openTailer()
  const text = `${time} ERROR m RequestID=1 a=2`
  await say(streams[0], hello(), line(1, text))
  streams[0].end()
  await advance(2000)
  await say(streams[1], hello(), missing, line(122, text))
  streams[1].end()
  await advance(2000)
  const next = "0198f3c3"
  await say(streams[2], hello({ run: next }), lineOf(next, 1, text))
  expect(rows()).toEqual([
    `gate ${text}`,
    "120 lines are missing",
    `gate ${text}`,
    restarted,
    `gate ${text}`,
  ])
  const [first, gap, , restart] = rowElements()
  expect(gap.className).toBe(restart.className)
  expect(gap.className).not.toBe(first.className)
})
