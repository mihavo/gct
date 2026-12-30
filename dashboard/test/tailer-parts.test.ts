import { readFileSync } from "node:fs"
import { join } from "node:path"
import { describe, expect, test } from "vitest"
import { takeApart, type Parts } from "@/tailer/parts"
import { checkerTable, gateLines, otherLines, time } from "./log-lines"
import { createDice } from "./tailer"

const opening = `${time} INFO `

function putTogether({ time, level, message, fields }: Parts) {
  return [
    ...(time === undefined ? [] : [time]),
    ...(level === undefined ? [] : [level]),
    message,
    ...fields.map(({ key, value }) => `${key}=${value}`),
  ].join(" ")
}

function read(text: string) {
  const parts = takeApart(text)
  expect(putTogether(parts)).toBe(text)
  const { time, level, message, fields } = parts
  return {
    time,
    level,
    message,
    fields: fields.map(({ key, value }) => [key, value]),
  }
}

function readRest(rest: string) {
  const { message, fields } = read(opening + rest)
  return [message, ...fields.map((field) => field.join("="))]
}

describe("a real line", () => {
  test.each([...gateLines, ...otherLines])(
    "is split: $text",
    ({ text, level, message, fields }) => {
      expect(read(text)).toEqual({ time, level, message, fields })
    }
  )

  test("is here for each message in the gate's log table", () => {
    const page = readFileSync(
      join(import.meta.dirname, "../../docs/reference/gate.mdx"),
      "utf8"
    )
    const table = page.split("\n## Log lines\n")[1].split("\n## ")[0]
    const documented = table
      .split("\n")
      .filter((row) => row.startsWith("| `"))
      .flatMap((row) => row.split(" | ")[0].match(/`[^`]+`/g)!)
      .map((message) => message.slice(1, -1))
    expect(documented.length).toBeGreaterThanOrEqual(19)
    expect(
      documented.filter(
        (known) =>
          !gateLines.some(({ message }) => message.trimEnd().endsWith(known))
      )
    ).toEqual([])
  })

  test.each(checkerTable)("of the checker's table stays whole: %s", (text) => {
    expect(takeApart(text)).toEqual({ message: text, fields: [] })
  })
})

describe("the date and time", () => {
  test.each([
    "2026/12/29 14:02:07",
    "2026/12/29 14:02:7 INFO m a=1",
    "2026/12/29 14:02 INFO m a=1",
    "2026/12/29  14:02:07 INFO m a=1",
    "2026/12/29\t14:02:07 INFO m a=1",
    "2026/12/29 14:02:07\tINFO m a=1",
    "2026/12/29 14:02:07.123456 INFO m a=1",
    "2026/12/29T14:02:07 INFO m a=1",
    "2026-12-29 14:02:07 INFO m a=1",
    "2026/1/29 14:02:07 INFO m a=1",
    "12026/12/29 14:02:07 INFO m a=1",
    " 2026/12/29 14:02:07 INFO m a=1",
    "[gate] 2026/12/29 14:02:07 INFO m a=1",
    "a\n2026/12/29 14:02:07 INFO m a=1",
    "٢٠٢٦/12/29 14:02:07 INFO m a=1",
    "time=2026-12-29T14:02:07Z level=WARN msg=m",
    "WARN m a=1",
    "",
  ])("that isn't in the form leaves the line whole: %j", (text) => {
    expect(takeApart(text)).toEqual({ message: text, fields: [] })
  })

  test("is taken only once", () => {
    expect(read(`${time} ${time} WARN m`)).toEqual({
      time,
      level: undefined,
      message: `${time} WARN m`,
      fields: [],
    })
  })
})

describe("the level", () => {
  test.each(["INFO", "WARN", "ERROR"])("%s is one", (level) => {
    expect(read(`${time} ${level} m a=1`)).toEqual({
      time,
      level,
      message: "m",
      fields: [["a", "1"]],
    })
  })

  test.each([
    "DEBUG m",
    "INFO+2 m",
    "WARN-1 m",
    "ERROR+4 m",
    "FATAL m",
    "WARNING m",
    "warn m",
    "WARN: m",
    "WARN\tm",
    "WARN",
    " WARN m",
    "the word WARN m",
    "[ERROR] m",
  ])("isn't %j", (message) => {
    expect(read(`${time} ${message}`)).toEqual({
      time,
      level: undefined,
      message,
      fields: [],
    })
  })

  test("is only the first word", () => {
    expect(read(`${time} INFO WARN ERROR m`)).toMatchObject({
      level: "INFO",
      message: "WARN ERROR m",
    })
  })
})

describe("the message and the fields", () => {
  test.each<[string, string[]]>([
    ["no fields", ["no fields"]],
    ["m a=1", ["m", "a=1"]],
    ["x = y == z", ["x = y == z"]],
    ["x=1 is set a=1", ["x=1 is set", "a=1"]],
    ["ends in = a=1", ["ends in =", "a=1"]],
    ['said "a=1 b=2" ok c=3', ['said "a=1 b=2" ok', "c=3"]],
    ["m a= b=2", ["m a=", "b=2"]],
    ['m a="" b=2', ["m", 'a=""', "b=2"]],
    ["m =a b=2", ["m =a", "b=2"]],
    ["m a==b c=1", ["m a==b", "c=1"]],
    ['m a="b"c d=1', ['m a="b"c', "d=1"]],
    ['m a=b"c d=1', ['m a=b"c', "d=1"]],
    ["m a=1 ", ["m a=1 "]],
    ["m a=1\tb=2", ["m a=1\tb=2"]],
    ["m\ta=1", ["m\ta=1"]],
    ["  a\t\tb   c  ", ["  a\t\tb   c  "]],
    ["  a\t\tb   c  d=1", ["  a\t\tb   c ", "d=1"]],
    [
      'm a="b  c\td = \\"e=f\\" g" h=1',
      ["m", 'a="b  c\td = \\"e=f\\" g"', "h=1"],
    ],
    [
      String.raw`m a="\\" b="\\\"" c=1`,
      ["m", String.raw`a="\\"`, String.raw`b="\\\""`, "c=1"],
    ],
    ['m "a b"=1 "c=\\"d"="e f"', ["m", '"a b"=1', '"c=\\"d"="e f"']],
    ['m a="שלום x=1" b=🐝 日=本', ["m", 'a="שלום x=1"', "b=🐝", "日=本"]],
    ["m <b>=</b>", ["m", "<b>=</b>"]],
  ])("of %j", (rest, expected) => {
    expect(readRest(rest)).toEqual(expected)
  })

  test.each([
    'm RequestID=1 err="open a=1 b=2',
    'm RequestID=1 err="',
    'm RequestID=1 err="a \\',
    'm RequestID=1 err="open a=1 b=2\\',
    'm RequestID=1 err="a \\" b=2 \\\\',
    'm RequestID=1 err="a \\" b=2',
  ])("stay whole when a value isn't closed: %j", (rest) => {
    expect(readRest(rest)).toEqual([rest])
  })

  test.each([1, 49, 50, 51, 52, 4000])("with %i fields", (count) => {
    const fields = Array.from({ length: count }, (_, index) => `k${index}=v`)
    const rest = `m ${fields.join(" ")}`
    expect(readRest(rest)).toEqual(count > 50 ? [rest] : ["m", ...fields])
  })

  test("count only the last run of fields against the limit", () => {
    const early = Array.from({ length: 60 }, (_, index) => `k${index}=v`)
    expect(readRest(`m ${early.join(" ")} then a=1`)).toEqual([
      `m ${early.join(" ")} then`,
      "a=1",
    ])
  })
})

describe("a line that ends too early", () => {
  const { text } = gateLines.find(
    ({ message }) => message === "upstream unreachable"
  )!
  const whole = read(text)

  test.each(Array.from({ length: text.length }, (_, index) => index))(
    "after %i characters has no wrong part",
    (length) => {
      const parts = read(text.slice(0, length))
      expect(parts.time).toBe(length > time.length ? time : undefined)
      expect(parts.level).toBe(
        length > `${time} ERROR`.length ? "ERROR" : undefined
      )
      const isInValue = length >= text.indexOf('err="') + 'err="'.length
      expect(isInValue ? parts.fields : []).toEqual([])
      for (const [index, [key, value]] of parts.fields.entries()) {
        const [wholeKey, wholeValue] = whole.fields[index]
        const isLast = index === parts.fields.length - 1
        expect(key).toBe(wholeKey)
        expect(value).toBe(
          isLast ? wholeValue.slice(0, value.length) : wholeValue
        )
      }
    }
  )

  test("keeps the fields when it ends right after one", () => {
    for (const count of [1, 2, 3]) {
      const fields = whole.fields.slice(0, count)
      const written = fields.map((field) => ` ${field.join("=")}`).join("")
      const start = `${time} ERROR upstream unreachable${written}`
      expect(text.startsWith(start)).toBe(true)
      expect(read(start).fields).toEqual(fields)
    }
  })
})

describe("made-up lines", () => {
  const roll = createDice(140)
  const pick = <T>(items: T[]) => items[roll(items.length)]
  const several = <T>(most: number, make: () => T) =>
    Array.from({ length: roll(most + 1) }, make)

  const pieces = [
    ...'ab= \t\\"é日🐝<>&:',
    ...["  ", '\\"', "k=v", ' k="', '" ', "WARN ", "ERROR", "INFO+2 "],
    ...["RequestID=1", " RequestID=", `${time} `, "שלום", "\u202e", "\u0000"],
    ...["\u2028", "\r", "\u00a0", "\ud800"],
  ]
  const words = ["plain", "WARN", "a=b", "x == y", '"said"', "tab\t", "", "🐝"]
  const keys = ["RequestID", "path", "duration:", "my key", 'q"k', "é", "a=b"]

  const quote = (text: string) =>
    /^[^\s"=]+$/.test(text) ? text : JSON.stringify(text)
  const makeText = () => several(8, () => pick(pieces)).join("")

  test("have the parts they were written with", () => {
    for (let count = 0; count < 10_000; count++) {
      const level = pick(["INFO", "WARN", "ERROR"])
      const message = `${several(4, () => pick(words)).join(" ")} end`
      const fields = several(6, () => [quote(pick(keys)), quote(makeText())])
      const written = fields.map((field) => ` ${field.join("=")}`).join("")
      const text = `${time} ${level} ${message}${written}`
      expect(read(text), text).toEqual({ time, level, message, fields })
    }
  })

  test("lose nothing when they are only noise", () => {
    let split = 0
    for (let count = 0; count < 10_000; count++) {
      const start = pick(["", time, `${time} `, opening, `${opening}m `])
      split += read(start + makeText() + makeText()).fields.length
    }
    expect(split).toBeGreaterThan(300)
  })
})

describe("a long line", () => {
  const long = 160 * 1024
  const generousMs = 10_000

  test.each([
    ["one word", "x"],
    ["spaces", " "],
    ["tabs", "\t"],
    ["quotes", '"'],
    ["quotes and spaces", '" '],
    ["spaces and open values", ' a="'],
    ["open values that end in a backslash", ' a="\\'],
    ["escaped quotes", '\\"'],
    ["escaped quotes and spaces", ' \\"'],
    ["values of escaped quotes", ' a=\\"'],
    ["backslashes", "\\"],
    ["equals signs", "="],
    ["short fields", " a=1"],
    ["quoted fields", ' "a"="b"'],
    ["fields with a wrong end", ' a="b"c'],
    ["keys without values", " a="],
    ["open quoted keys", ' "a'],
    ["dates", `${time} `],
  ])("of %s is split quickly", (_, piece) => {
    const body = piece.repeat(Math.ceil(long / piece.length))
    const texts = ["", "m ", 'm a="', 'm "', "m a=", "m a=1 "].flatMap(
      (start) => ["", '"', "\\", " z=1", '" z'].map((end) => start + body + end)
    )
    const started = performance.now()
    for (const text of texts) {
      const parts = takeApart(opening + text)
      expect(performance.now() - started).toBeLessThan(generousMs)
      expect(putTogether(parts) === opening + text).toBe(true)
    }
  })
})
