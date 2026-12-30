import { screen, within } from "@testing-library/react"
import { expect, onTestFinished, vi } from "vitest"
import { advance, holdStreams, openDashboardAt, type HeldStream } from "./dashboard"
import { reply } from "./reading"

export const run = "0198f3c2"

const start = Date.parse("2026-12-29T14:02:07Z")
const drawnWithinMs = 100

export function timeAt(milliseconds: number) {
  return new Date(start + milliseconds).toISOString()
}

export function hello(changes: object = {}) {
  return `event: hello\ndata: ${JSON.stringify({
    run,
    now: "2026-12-29T14:02:07Z",
    sources: ["gate", "checker"],
    ...changes,
  })}\n\n`
}

export function line(number: number, text: string, changes: object = {}) {
  return lineOf(run, number, text, changes)
}

export function lineOf(
  run: string,
  number: number,
  text: string,
  changes: object = {}
) {
  return `id: ${run}-${number}\nevent: line\ndata: ${JSON.stringify({
    source: "gate",
    read_at: timeAt(0),
    text,
    ...changes,
  })}\n\n`
}

export function manyLines(from: number, to: number) {
  let sent = ""
  for (let number = from; number <= to; number++) {
    sent += line(number, `line ${number}`)
  }
  return sent
}

export function alive(milliseconds: number) {
  return `event: alive\ndata: ${JSON.stringify({ now: timeAt(milliseconds) })}\n\n`
}

export function missingLines(lines: unknown) {
  return `event: missing\ndata: ${JSON.stringify({ lines })}\n\n`
}

export const missing = missingLines(120)

export const restarted = "The tailer was restarted, lines may be missing"

export const failure = () => new Response("", { status: 500 })

export function createDice(seed: number) {
  let state = seed
  return (sides: number) => {
    state = (Math.imul(state ^ (state >>> 15), 0x2c1b3c6d) + 0x9e3779b9) | 0
    const mixed = Math.imul(state ^ (state >>> 13), 0x297a2d39)
    return ((mixed ^ (mixed >>> 16)) >>> 0) % sides
  }
}

type Answers = {
  tailer: (request: Request) => Response | Promise<Response>
  checker: () => Response
}

export function askedAfter({ request }: HeldStream) {
  return new URL(request.url).searchParams.get("after")
}

function expectNoLineAgain(stream: HeldStream) {
  const { send } = stream
  const [, afterRun, after] = askedAfter(stream)?.match(/^(.*)-(\d+)$/) ?? []
  const decoder = new TextDecoder()
  let rest = ""
  stream.send = (piece) => {
    const text =
      typeof piece === "string" ? piece : decoder.decode(piece, { stream: true })
    const complete = (rest + text).split(/[\r\n]/)
    rest = complete.pop()!
    for (const field of complete) {
      const [, run, number] = field.match(/^id: (.*)-(\d+)$/) ?? []
      if (run === afterRun && Number(number) <= Number(after)) {
        throw new Error(`the page asked for lines after ${after}, not ${number}`)
      }
    }
    send(piece)
  }
}

function expectNoSharedKeys() {
  const logged = vi.spyOn(console, "error")
  onTestFinished(() => {
    const messages = logged.mock.calls.map((call) => call.join(" "))
    logged.mockRestore()
    expect(messages.filter((text) => text.includes("same key"))).toEqual([])
  })
}

export async function openTailer(address = "/tailer") {
  expectNoSharedKeys()
  const { streams, openStreams, program: open } = holdStreams()
  const program = (request: Request) => {
    const response = open(request)
    expectNoLineAgain(streams.at(-1)!)
    return response
  }
  const answers: Answers = { tailer: program, checker: () => reply() }
  const asked: number[] = []
  const page = await openDashboardAt(address, {
    checker: () => answers.checker(),
    tailer: (request) => {
      asked.push(performance.now())
      return answers.tailer(request)
    },
  })
  return { ...page, streams, openStreams, hold: program, answers, asked }
}

export async function say(stream: HeldStream, ...pieces: string[]) {
  for (const piece of pieces) {
    stream.send(piece)
  }
  await advance(drawnWithinMs)
}

export function list() {
  return screen.queryByRole("region", { name: "Lines" })
}

export function rows() {
  return [...(list()?.querySelectorAll("li") ?? [])].map(
    ({ textContent }) => textContent
  )
}

export function rowElements() {
  return [...(list()?.querySelectorAll("li") ?? [])]
}

export function asOnScreen(node: Node): string {
  if (!(node instanceof Element)) {
    return node.textContent ?? ""
  }
  const parts = [...node.childNodes].map(asOnScreen)
  return (node.getAttribute("dir") === "rtl" ? parts.reverse() : parts).join("")
}

export function readState() {
  const main = screen.getByRole("main")
  const heading = within(main).getByRole("heading", { level: 1, name: "Tailer" })
  const header = heading.closest("header")!.textContent.slice("Tailer".length)
  const alerts = screen.queryAllByRole("alert").map((alert) => alert.textContent)
  const withoutLines = main.cloneNode(true) as HTMLElement
  withoutLines.querySelector("[aria-label='Lines']")?.remove()
  return { header, alerts, text: withoutLines.textContent }
}

export function expectLive() {
  const { header, alerts, text } = readState()
  expect(header).toMatch(/^Live, /)
  expect(alerts).toEqual([])
  expect(text).not.toContain("Can't reach")
}

export function expectLoading() {
  const { header, alerts, text } = readState()
  expect(header).toMatch(/^Loading lines/)
  expect(alerts).toEqual([])
  expect(text).not.toMatch(/Can't reach|No lines/)
}

export function expectLost() {
  const { header, alerts } = readState()
  expect(header).toMatch(/^Can't reach the tailer/)
  expect(alerts).toHaveLength(1)
  expect(alerts[0]).toContain("Can't reach the tailer")
}
