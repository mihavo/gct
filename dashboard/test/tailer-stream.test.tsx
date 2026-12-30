import { describe, expect, test } from "vitest"
import { advance } from "./dashboard"
import {
  alive,
  expectLive,
  expectLoading,
  expectLost,
  hello,
  line,
  missing,
  openTailer,
  rows,
  run,
  say,
} from "./tailer"

const bytes = (text: string) => new TextEncoder().encode(text)

const breaks = [
  ["\\n", "\n"],
  ["\\r\\n", "\r\n"],
  ["\\r", "\r"],
] as const

describe("the stream's pieces", () => {
  test.each(breaks)("can end at every byte, with %s", async (_, lineBreak) => {
    const { streams } = await openTailer()
    await say(streams[0], hello())
    const event = (number: number) =>
      bytes(line(number, "é 🐝 end").replaceAll("\n", lineBreak))
    const { length } = event(100)

    for (let at = 1; at < length; at++) {
      const whole = event(100 + at)
      streams[0].send(whole.slice(0, at))
      await advance(0)
      streams[0].send(whole.slice(at))
      await advance(0)
    }
    await advance(100)

    expect(rows()).toEqual(Array(length - 1).fill("gate é 🐝 end"))
    expectLive()
    expect(streams).toHaveLength(1)
  })

  test.each(breaks)("can be single bytes, with %s", async (_, lineBreak) => {
    const { streams } = await openTailer()
    const sent =
      hello() + line(1, "é 🐝") + alive(0) + line(2, "") + line(3, "last")
    for (const byte of bytes(sent.replaceAll("\n", lineBreak))) {
      streams[0].send(new Uint8Array([byte]))
      await advance(0)
    }
    await advance(100)

    expect(rows()).toEqual(["gate é 🐝", "gate ", "gate last"])
    expect(streams).toHaveLength(1)
  })

  test("can hold several events and the start of another", async () => {
    const { streams } = await openTailer()
    const third = line(123, "three")
    await say(
      streams[0],
      hello() + line(1, "one") + missing + line(122, "two") + third.slice(0, 40)
    )
    const first = ["gate one", "120 lines are missing", "gate two"]
    expect(rows()).toEqual(first)

    await say(streams[0], third.slice(40))
    expect(rows()).toEqual([...first, "gate three"])
  })

  test("don't show a line before its event is complete", async () => {
    const { streams } = await openTailer()
    await say(streams[0], hello(), line(1, "one"), line(2, "two").slice(0, -1))
    expect(rows()).toEqual(["gate one"])

    streams[0].end()
    await advance(100)
    expect(rows()).toEqual(["gate one"])
  })
})

describe("an event", () => {
  test("is read whatever the order of its fields and its spaces", async () => {
    const { streams } = await openTailer()
    const data = (text: string) =>
      JSON.stringify({ source: "gate", read_at: "2026-12-29T14:02:07Z", text })
    await say(
      streams[0],
      hello(),
      `data: ${data("data first")}\nevent: line\nid: ${run}-1\n\n`,
      `id:${run}-2\nevent:line\ndata:${data("no spaces")}\n\n`,
      `retry: 10\nid: ${run}-3\nevent: line\nother\ndata: ${data("more fields")}\n\n`
    )
    expect(rows()).toEqual([
      "gate data first",
      "gate no spaces",
      "gate more fields",
    ])
    expectLive()
  })

  test("that the page doesn't know is ignored, and so is a comment", async () => {
    const { streams } = await openTailer()
    await say(
      streams[0],
      hello(),
      ": a comment\n\n",
      line(1, "one"),
      "data: without a name\n\n",
      "event: later\ndata: not JSON\n\n",
      `: a comment\n${line(2, "two")}`,
      "event: line\n\n",
      "\n\n\n",
      line(3, "three")
    )
    expect(rows()).toEqual(["gate one", "gate two", "gate three"])
    expectLive()
    expect(streams).toHaveLength(1)
  })

  test.each([
    "2026-12-29T14:02:07Z",
    "2026-12-29T14:02:07.1Z",
    "2026-12-29T14:02:07.120456789Z",
  ])("can have the time %s", async (time) => {
    const { streams } = await openTailer()
    await say(
      streams[0],
      hello({ now: time }),
      line(1, "one", { read_at: time }),
      `event: alive\ndata: {"now": "${time}"}\n\n`
    )
    expect(rows()).toEqual(["gate one"])
    expectLive()
  })

  test("may have fields that the page doesn't know", async () => {
    const { streams } = await openTailer()
    await say(streams[0], hello({ more: 1 }), line(1, "one", { more: {} }))
    expect(rows()).toEqual(["gate one"])
    expectLive()
  })
})

describe("a connection", () => {
  test.each([
    ["a line", line(1, "early")],
    ["a sign of life", alive(0)],
    ["a hello that isn't JSON", "event: hello\ndata: {\n\n"],
    ["a hello that is null", "event: hello\ndata: null\n\n"],
    ["a hello without a run", hello({ run: undefined })],
    ["a hello with a wrong time", hello({ now: "today" })],
    ["a hello without sources", hello({ sources: undefined })],
    ["a hello with a source that is a number", hello({ sources: [1] })],
  ])("that starts with %s is lost and tried again", async (_, first) => {
    const { streams, openStreams } = await openTailer()
    await say(streams[0], first + hello() + line(2, "after"))

    expectLost()
    expect(rows()).toEqual([])
    expect(openStreams()).toEqual([])

    await advance(2000)
    expect(streams).toHaveLength(2)
    await say(streams[1], hello(), line(1, "good"))
    expect(rows()).toEqual(["gate good"])
    expectLive()
  })

  test.each([
    ["isn't JSON", `id: ${run}-2\nevent: line\ndata: {"source"\n\n`],
    ["has no text", line(2, "", { text: undefined })],
    ["has no source", line(2, "bad", { source: undefined })],
    ["has no time", line(2, "bad", { read_at: undefined })],
    ["has no id", line(2, "bad").replace(/^id.*\n/, "")],
  ])("is lost at a line that %s, and the lines stay", async (_, bad) => {
    const { streams, openStreams } = await openTailer()
    await say(streams[0], hello(), line(1, "one"), bad + line(3, "three"))

    expectLost()
    expect(rows()).toEqual(["gate one"])
    expect(openStreams()).toEqual([])
  })

  test("is still loading after an unknown event before hello", async () => {
    const { streams } = await openTailer()
    await say(streams[0], "event: later\ndata: {}\n\n")
    expectLoading()
    await say(streams[0], hello())
    expectLive()
  })
})
